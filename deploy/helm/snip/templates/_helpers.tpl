{{- define "snip.fullname" -}}
{{- if contains .Chart.Name .Release.Name -}}{{ .Release.Name | trunc 63 | trimSuffix "-" }}{{- else -}}{{ printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" }}{{- end -}}
{{- end -}}

{{- define "snip.labels" -}}
app.kubernetes.io/part-of: snip
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ include "snip.tag" . | quote }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "snip.selector" -}}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/name: {{ .name }}
{{- end -}}

{{- define "snip.tag" -}}
{{- default .Chart.AppVersion .Values.image.tag -}}
{{- end -}}

{{- define "snip.image" -}}
{{- $reg := .root.Values.image.registry -}}
{{- if $reg -}}{{ printf "%s/%s:%s" (trimSuffix "/" $reg) .name (include "snip.tag" .root) }}{{- else -}}{{ printf "snip-%s:%s" .name (include "snip.tag" .root) }}{{- end -}}
{{- end -}}

{{- define "snip.redisHost" -}}
{{- if eq .Values.redis.mode "internal" -}}{{ include "snip.fullname" . }}-redis{{- else -}}{{ required "redis.host is required when redis.mode=external" .Values.redis.host }}{{- end -}}
{{- end -}}

{{/* The three app components, iterated by the workload templates. */}}
{{- define "snip.components" -}}
{{- list "api" "web" "worker" | toJson -}}
{{- end -}}

{{/* Pod template labels: selector labels plus non-identifying metadata. */}}
{{- define "snip.podLabels" -}}
{{ include "snip.selector" . }}
app.kubernetes.io/part-of: snip
app.kubernetes.io/version: {{ include "snip.tag" .root | quote }}
{{- end -}}
