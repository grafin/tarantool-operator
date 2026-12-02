{{- define "tarantool-base-operator.pdb" -}}
{{- if .Values.podDisruptionBudget.enabled }}
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: {{ include "tarantool-base-operator.fullname" . }}-lifecycle
  namespace: {{ include "tarantool-base-operator.namespace" . | quote }}
  labels:
    {{- include "tarantool-base-operator.labels" . | nindent 4 }}
    app.kubernetes.io/component: lifecycle-manager
spec:
  selector:
    matchLabels:
      {{- include "tarantool-base-operator.selectorLabels" . | nindent 6 }}
  {{- with .Values.podDisruptionBudget.minAvailable }}
  minAvailable: {{ . }}
  {{- else }}
  maxUnavailable: {{ .Values.podDisruptionBudget.maxUnavailable | default 1 }}
  {{- end }}
{{- end }}
{{- end -}}
