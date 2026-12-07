{{- define "cats.fullname" -}}
{{ .Release.Name }}-api
{{- end }}

{{- define "cats.imageTag" -}}
{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end }}

{{- define "cats.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "cats.labels" -}}
{{ include "cats.selectorLabels" . }}
app.kubernetes.io/version: {{ include "cats.imageTag" . | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end }}
