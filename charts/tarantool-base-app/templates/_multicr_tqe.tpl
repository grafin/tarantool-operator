{{/*
  TQE product CR manifests (TqeCluster + TqeStorage + TqeRouters).
*/}}
{{- define "tarantool-base-app.tqeMulticrManifests" -}}
{{- $root := . -}}
{{- $v := dict "root" $root -}}
{{- include "tarantool-base-app.resolveRoles" $v -}}
{{- $name := include "tarantool-base-app.name" $root -}}
{{- $passSecret := include "tarantool-base-app.clientPasswordSecretName" $root -}}
{{- $scaleDown := $root.Values.scaleDownPolicy | default "Forbid" -}}
apiVersion: queue.dataplatform.vk.team/v1alpha1
kind: TqeCluster
metadata:
  {{- include "tarantool-base-app.multicrObjectMeta" $root | nindent 2 }}
spec:
  image:
    repository: {{ include "tarantool-base-app.imageRepository" $root | quote }}
    tag: {{ $root.Values.image.tag | quote }}
  credentialsSecret: {{ $passSecret | quote }}
  {{- include "tarantool-base-app.multicrConfigStorage" $root | nindent 2 }}
  {{- if $root.Values.jobsImage }}
  jobsImage: {{ $root.Values.jobsImage | quote }}
  {{- end }}
  {{- with $root.Values.queues }}
  queues:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $root.Values.grpc }}
  grpc:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- if $root.Values.tls.enabled }}
  tls:
    enabled: true
    {{- if $root.Values.tls.existingSecret }}
    existingSecret: {{ $root.Values.tls.existingSecret | quote }}
    {{- end }}
    {{- if $root.Values.tls.mountPath }}
    mountPath: {{ $root.Values.tls.mountPath | quote }}
    {{- end }}
  {{- end }}
  {{- include "tarantool-base-app.configSpec" (dict "config" $root.Values.config "indent" 2) }}
  {{- include "tarantool-base-app.multicrBackupSpec" $root | nindent 2 }}
---
apiVersion: queue.dataplatform.vk.team/v1alpha1
kind: TqeStorage
metadata:
  name: storages
  namespace: {{ include "tarantool-base-app.namespace" $root | quote }}
  labels:
    {{- include "tarantool-base-app.labels" $root | nindent 4 }}
spec:
  clusterName: {{ $name | quote }}
  replicasets: {{ index $v "shards" | int }}
  replicas: {{ index $v "rf" | int }}
  scaleDownPolicy: {{ $scaleDown | quote }}
  {{- include "tarantool-base-app.multicrPersistence" (dict "v" $v) | nindent 2 }}
  {{- include "tarantool-base-app.rolePodTemplate" (dict "v" $v "role" "storage") | nindent 2 }}
---
apiVersion: queue.dataplatform.vk.team/v1alpha1
kind: TqeRouters
metadata:
  name: routers
  namespace: {{ include "tarantool-base-app.namespace" $root | quote }}
  labels:
    {{- include "tarantool-base-app.labels" $root | nindent 4 }}
spec:
  clusterName: {{ $name | quote }}
  replicas: {{ index $v "routers" | int }}
  {{- include "tarantool-base-app.rolePodTemplate" (dict "v" $v "role" "router") | nindent 2 }}
{{- include "tarantool-base-app.multicrOpsManifests" (dict "root" $root "name" $name "apiGroup" "queue.dataplatform.vk.team/v1alpha1" "restoreKind" "TqeRestore") }}
{{- end -}}
