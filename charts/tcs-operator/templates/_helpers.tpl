{{- define "tcs-operator.name" -}}
{{- include "tarantool-base-operator.name" . -}}
{{- end -}}

{{- define "tcs-operator.fullname" -}}
{{- default .Chart.Name .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tcs-operator.namespace" -}}
{{- default .Release.Namespace .Values.namespace | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tcs-operator.labels" -}}
{{- include "tarantool-base-operator.labels" . -}}
{{- end -}}

{{- define "tcs-operator.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default "tcs-operator-controller-manager" .Values.serviceAccount.name -}}
{{- else -}}
{{- required "serviceAccount.name required when create=false" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}
