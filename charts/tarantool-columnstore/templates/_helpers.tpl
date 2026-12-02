{{- define "tarantool-columnstore.fullname" -}}
{{- include "tarantool-base-app.fullname" . -}}
{{- end -}}

{{- define "tarantool-columnstore.namespace" -}}
{{- include "tarantool-base-app.namespace" . -}}
{{- end -}}

{{- define "tarantool-columnstore.labels" -}}
{{- include "tarantool-base-app.labels" . -}}
{{- end -}}

{{- define "tarantool-columnstore.jobsServiceAccountName" -}}
{{- include "tarantool-base-app.jobsServiceAccountName" . -}}
{{- end -}}

{{- define "tarantool-columnstore.clientPasswordSecretName" -}}
{{- include "tarantool-base-app.clientPasswordSecretName" . -}}
{{- end -}}
