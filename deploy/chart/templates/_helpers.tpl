{{- define "koshpal.labels" -}}
app.kubernetes.io/name: koshpal
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}
