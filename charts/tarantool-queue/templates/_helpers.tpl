{{- define "tarantool-queue.fullname" -}}
{{- include "tarantool-base-app.fullname" . -}}
{{- end -}}

{{- define "tarantool-queue.namespace" -}}
{{- include "tarantool-base-app.namespace" . -}}
{{- end -}}

{{- define "tarantool-queue.labels" -}}
{{- include "tarantool-base-app.labels" . -}}
{{- end -}}

{{- define "tarantool-queue.jobsServiceAccountName" -}}
{{- include "tarantool-base-app.jobsServiceAccountName" . -}}
{{- end -}}

{{- define "tarantool-queue.clientPasswordSecretName" -}}
{{- include "tarantool-base-app.clientPasswordSecretName" . -}}
{{- end -}}

{{- define "tarantool-queue.consumerPasswordSecretName" -}}
{{- .Values.grpcUserSecrets.consumerSecretName | default (printf "%s-consumer-password" (include "tarantool-base-app.fullname" .)) -}}
{{- end -}}

{{- define "tarantool-queue.grpcEnabled" -}}
{{- if or (gt (.Values.grpc.producerReplicas | int) 0) (gt (.Values.grpc.consumerReplicas | int) 0) (and .Values.grpc.pubsub .Values.grpc.pubsub.enabled) -}}true{{- end -}}
{{- end -}}
