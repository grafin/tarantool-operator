{{- define "tarantooldb.anyBackup" -}}
{{- $b := .Values.backup -}}
{{- $b.boxBackup.enabled -}}
{{- end -}}

{{- define "tarantooldb.trustBundleSecretName" -}}
{{- if .Values.trustBundle.existingSecret -}}
{{- .Values.trustBundle.existingSecret -}}
{{- else -}}
{{- printf "%s-ca-certificate-bundle" (include "tarantool-base-app.name" .) -}}
{{- end -}}
{{- end -}}

{{- define "tarantooldb.trustBundleEnabled" -}}
{{- if or .Values.trustBundle.enabled .Values.trustBundle.existingSecret -}}true{{- end -}}
{{- end -}}
