{{- define "tarantool-base-operator.metricsService" -}}
{{- if and .Values.metrics.service .Values.metrics.service.enabled }}
apiVersion: v1
kind: Service
metadata:
  name: {{ include "tarantool-base-operator.fullname" . }}-metrics
  namespace: {{ include "tarantool-base-operator.namespace" . | quote }}
  labels:
    {{- include "tarantool-base-operator.labels" . | nindent 4 }}
  {{- with .Values.metrics.service.annotations }}
  annotations:
    {{- toYaml . | nindent 4 }}
  {{- end }}
spec:
  type: {{ .Values.metrics.service.type | default "ClusterIP" | quote }}
  ports:
    - name: metrics
      port: {{ .Values.metrics.service.port | default (include "tarantool-base-operator.metricsPort" .) }}
      targetPort: metrics
      protocol: TCP
      {{- if .Values.metrics.secure }}
      appProtocol: https
      {{- end }}
  selector:
    {{- include "tarantool-base-operator.selectorLabels" . | nindent 4 }}
{{- end }}
{{- end -}}
