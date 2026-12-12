// Package store is the Redis data layer shared by the api and worker services.
//
// Keys:
//
//	link:{code}            hash  {url, created_at}
//	links:recent           list  newest codes first (capped)
//	clicks:{code}          int   total clicks, written only by the worker
//	clicks:{date}:{code}   int   daily clicks, written only by the worker
//	stream:clicks          stream of click events (api -> worker)
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	ClickStream   = "stream:clicks"
	ConsumerGroup = "click-aggregators"
	recentKey     = "links:recent"
	recentMax     = 50
	codeAlphabet  = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	codeLength    = 7
)

var (
	ErrNotFound   = errors.New("link not found")
	ErrInvalidURL = errors.New("url must be an absolute http or https URL")
)

type Link struct {
	Code      string    `json:"code"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
	Clicks    int64     `json:"clicks"`
}

type Store struct {
	rdb *redis.Client
	now func() time.Time
}

func New(rdb *redis.Client) *Store { return &Store{rdb: rdb, now: time.Now} }

func (s *Store) Ping(ctx context.Context) error { return s.rdb.Ping(ctx).Err() }

// ValidateURL accepts only absolute http(s) URLs with a host.
func ValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ErrInvalidURL
	}
	return nil
}

func newCode() (string, error) {
	b := make([]byte, codeLength)
	max := big.NewInt(int64(len(codeAlphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = codeAlphabet[n.Int64()]
	}
	return string(b), nil
}

// Create stores a new short link. HSETNX on the url field makes code
// collisions safe without a separate lock.
func (s *Store) Create(ctx context.Context, rawURL string) (Link, error) {
	if err := ValidateURL(rawURL); err != nil {
		return Link{}, err
	}
	now := s.now().UTC()
	for attempt := 0; attempt < 5; attempt++ {
		code, err := newCode()
		if err != nil {
			return Link{}, err
		}
		key := "link:" + code
		ok, err := s.rdb.HSetNX(ctx, key, "url", rawURL).Result()
		if err != nil {
			return Link{}, err
		}
		if !ok {
			continue
		}
		pipe := s.rdb.TxPipeline()
		pipe.HSet(ctx, key, "created_at", now.Format(time.RFC3339))
		pipe.LPush(ctx, recentKey, code)
		pipe.LTrim(ctx, recentKey, 0, recentMax-1)
		if _, err := pipe.Exec(ctx); err != nil {
			return Link{}, err
		}
		return Link{Code: code, URL: rawURL, CreatedAt: now}, nil
	}
	return Link{}, errors.New("could not allocate a unique code")
}

// Get returns a link with its aggregated click count.
func (s *Store) Get(ctx context.Context, code string) (Link, error) {
	pipe := s.rdb.Pipeline()
	h := pipe.HGetAll(ctx, "link:"+code)
	c := pipe.Get(ctx, "clicks:"+code)
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return Link{}, err
	}
	fields := h.Val()
	if fields["url"] == "" {
		return Link{}, ErrNotFound
	}
	created, _ := time.Parse(time.RFC3339, fields["created_at"])
	clicks, _ := strconv.ParseInt(c.Val(), 10, 64)
	return Link{Code: code, URL: fields["url"], CreatedAt: created, Clicks: clicks}, nil
}

// Recent lists the newest links.
func (s *Store) Recent(ctx context.Context, n int64) ([]Link, error) {
	codes, err := s.rdb.LRange(ctx, recentKey, 0, n-1).Result()
	if err != nil {
		return nil, err
	}
	out := make([]Link, 0, len(codes))
	for _, code := range codes {
		l, err := s.Get(ctx, code)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// RecordClick appends a click event to the stream. The redirect path never
// writes counters itself: the worker aggregates asynchronously, so a slow
// aggregation never slows a redirect.
func (s *Store) RecordClick(ctx context.Context, code, userAgent string) error {
	return s.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: ClickStream,
		MaxLen: 100000,
		Approx: true,
		Values: map[string]any{"code": code, "ts": s.now().UTC().Unix(), "ua": userAgent},
	}).Err()
}

// EnsureGroup creates the consumer group if it does not exist yet.
func (s *Store) EnsureGroup(ctx context.Context) error {
	err := s.rdb.XGroupCreateMkStream(ctx, ClickStream, ConsumerGroup, "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return err
	}
	return nil
}

// ReadClicks blocks up to block waiting for new events for this consumer.
func (s *Store) ReadClicks(ctx context.Context, consumer string, count int64, block time.Duration) ([]redis.XMessage, error) {
	res, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    ConsumerGroup,
		Consumer: consumer,
		Streams:  []string{ClickStream, ">"},
		Count:    count,
		Block:    block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(res) == 0 {
		return nil, nil
	}
	return res[0].Messages, nil
}

// ClaimStale takes over events another consumer read but never acked (for
// example a worker pod that was OOM-killed mid-batch).
func (s *Store) ClaimStale(ctx context.Context, consumer string, minIdle time.Duration) ([]redis.XMessage, error) {
	msgs, _, err := s.rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream:   ClickStream,
		Group:    ConsumerGroup,
		Consumer: consumer,
		MinIdle:  minIdle,
		Start:    "0-0",
		Count:    100,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	return msgs, err
}

// ApplyClicks increments counters for a batch and acknowledges it in one
// transaction, so a worker crash mid-batch never double counts.
func (s *Store) ApplyClicks(ctx context.Context, msgs []redis.XMessage) error {
	if len(msgs) == 0 {
		return nil
	}
	pipe := s.rdb.TxPipeline()
	ids := make([]string, 0, len(msgs))
	for _, m := range msgs {
		ids = append(ids, m.ID)
		code, _ := m.Values["code"].(string)
		if code == "" {
			continue
		}
		day := s.now().UTC().Format("2006-01-02")
		if tsRaw, ok := m.Values["ts"].(string); ok {
			if ts, err := strconv.ParseInt(tsRaw, 10, 64); err == nil {
				day = time.Unix(ts, 0).UTC().Format("2006-01-02")
			}
		}
		pipe.Incr(ctx, "clicks:"+code)
		dk := fmt.Sprintf("clicks:%s:%s", day, code)
		pipe.Incr(ctx, dk)
		pipe.Expire(ctx, dk, 35*24*time.Hour)
	}
	pipe.XAck(ctx, ClickStream, ConsumerGroup, ids...)
	_, err := pipe.Exec(ctx)
	return err
}

// Lag returns the number of stream entries not yet delivered to the group.
func (s *Store) Lag(ctx context.Context) (int64, error) {
	groups, err := s.rdb.XInfoGroups(ctx, ClickStream).Result()
	if err != nil {
		return 0, err
	}
	for _, g := range groups {
		if g.Name == ConsumerGroup {
			return g.Lag, nil
		}
	}
	return 0, nil
}

// DailyClicks returns per-code click counts for a day.
func (s *Store) DailyClicks(ctx context.Context, day string) (map[string]int64, error) {
	out := map[string]int64{}
	iter := s.rdb.Scan(ctx, 0, "clicks:"+day+":*", 200).Iterator()
	prefix := "clicks:" + day + ":"
	for iter.Next(ctx) {
		key := iter.Val()
		v, err := s.rdb.Get(ctx, key).Int64()
		if err != nil {
			continue
		}
		out[key[len(prefix):]] = v
	}
	return out, iter.Err()
}
