{{/*
  TCS product CR manifests (TcsCluster + TcsAggregator).
*/}}
{{- define "tarantool-base-app.tcsMulticrManifests" -}}
{{- $root := . -}}
{{- $v := dict "root" $root -}}
{{- include "tarantool-base-app.resolveRoles" $v -}}
{{- $name := include "tarantool-base-app.name" $root -}}
{{- $passSecret := include "tarantool-base-app.clientPasswordSecretName" $root -}}
{{- $scaleDown := $root.Values.scaleDownPolicy | default "Forbid" -}}
apiVersion: columnstore.dataplatform.vk.team/v1alpha1
kind: TcsCluster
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
  {{- if $root.Values.command }}
  command: {{ $root.Values.command | quote }}
  {{- end }}
  {{- with $root.Values.aggregatorSchema }}
  aggregatorSchema:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $root.Values.manualLeaders }}
  manualLeaders:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $root.Values.scheduler }}
  scheduler:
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
apiVersion: columnstore.dataplatform.vk.team/v1alpha1
kind: TcsAggregator
metadata:
  name: aggregators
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
{{- include "tarantool-base-app.multicrOpsManifests" (dict "root" $root "name" $name "apiGroup" "columnstore.dataplatform.vk.team/v1alpha1" "restoreKind" "TcsRestore") }}
{{- end -}}
