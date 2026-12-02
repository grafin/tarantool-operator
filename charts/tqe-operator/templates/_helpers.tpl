{{- define "tqe-operator.name" -}}
{{- include "tarantool-base-operator.name" . -}}
{{- end -}}

{{- define "tqe-operator.fullname" -}}
{{- default .Chart.Name .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tqe-operator.namespace" -}}
{{- default .Release.Namespace .Values.namespace | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tqe-operator.labels" -}}
{{- include "tarantool-base-operator.labels" . -}}
{{- end -}}

{{- define "tqe-operator.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default "tqe-operator-controller-manager" .Values.serviceAccount.name -}}
{{- else -}}
{{- required "serviceAccount.name required when create=false" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}
