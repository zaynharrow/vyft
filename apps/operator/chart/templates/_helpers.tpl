{{- define "vyft.fullname" -}}
{{- if contains .Chart.Name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "vyft.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "vyft.labels" -}}
{{ include "vyft.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "vyft.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "vyft.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{/* parentRefs for an HTTPRoute: explicit values, else gateway.ref.
     Call with (list <parentRefs> <values key for errors> $). */}}
{{- define "vyft.parentRefs" -}}
{{- $refs := index . 0 -}}
{{- $key := index . 1 -}}
{{- $root := index . 2 -}}
{{- if $refs -}}
{{- toYaml $refs -}}
{{- else if $root.Values.gateway.ref -}}
{{- $parts := splitList "/" $root.Values.gateway.ref -}}
- namespace: {{ index $parts 0 }}
  name: {{ index $parts 1 }}
{{- if eq (len $parts) 3 }}
  sectionName: {{ index $parts 2 }}
{{- end }}
{{- else -}}
{{- fail (printf "%s.enabled needs %s.parentRefs or gateway.ref" $key $key) -}}
{{- end -}}
{{- end -}}

{{- define "vyft.webhookParentRefs" -}}
{{- include "vyft.parentRefs" (list .Values.webhook.route.parentRefs "webhook.route" .) -}}
{{- end -}}

{{- define "vyft.uiParentRefs" -}}
{{- include "vyft.parentRefs" (list .Values.ui.route.parentRefs "ui.route" .) -}}
{{- end -}}

{{- define "vyft.ui.fullname" -}}
{{- printf "%s-ui" (include "vyft.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "vyft.ui.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}-ui
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "vyft.ui.labels" -}}
{{ include "vyft.ui.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}
