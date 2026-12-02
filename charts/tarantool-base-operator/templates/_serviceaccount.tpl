{{- define "tarantool-base-operator.serviceAccount" -}}
{{- if .Values.serviceAccount.create }}
apiVersion: v1
kind: ServiceAccount
metadata:
  name: {{ include "tarantool-base-operator.serviceAccountName" . }}
  namespace: {{ include "tarantool-base-operator.namespace" . | quote }}
  labels:
    {{- include "tarantool-base-operator.labels" . | nindent 4 }}
{{- end }}
{{- end -}}
