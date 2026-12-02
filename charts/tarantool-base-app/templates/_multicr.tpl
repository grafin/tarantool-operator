{{/*
  Product CR manifests (TdbCluster + TdbStorage + TdbRouters + optional ops CRs).
*/}}
{{- define "tarantool-base-app.multicrObjectMeta" -}}
{{- $name := include "tarantool-base-app.name" . -}}
name: {{ $name | quote }}
namespace: {{ include "tarantool-base-app.namespace" . | quote }}
labels:
  {{- include "tarantool-base-app.labels" . | nindent 2 }}
annotations:
  {{ include "tarantool-base-app.platformJobsServiceAccountAnnKey" . }}: {{ include "tarantool-base-app.jobsServiceAccountName" . | quote }}
  {{- include "tarantool-base-app.platformLifecycleAnnotations" . | nindent 2 }}
  {{- with .Values.annotations }}
  {{- toYaml . | nindent 2 }}
  {{- end }}
{{- end -}}

{{- define "tarantool-base-app.multicrConfigStorage" -}}
{{- $root := . -}}
{{- $v := dict "root" $root -}}
{{- include "tarantool-base-app.resolveRoles" $v -}}
{{- $cd := $root.Values.configDelivery | default dict -}}
{{- $mode := default "file" $cd.type -}}
{{- if eq $mode "file" -}}
configStorage:
  file: {}
{{- else if eq $mode "etcd" -}}
configStorage:
  etcd:
    managed:
      replicas: {{ index $v "etcdN" | int }}
{{- else if eq $mode "tarantool" -}}
configStorage:
  tarantool:
    managed:
      replicas: {{ default 1 (($root.Values.configStorage | default dict).tarantool | default dict).replicas | int }}
{{- else -}}
{{- fail (printf "configDelivery.type %q unsupported (file|etcd|tarantool)" $mode) -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-app.multicrPersistence" -}}
{{- $v := .v -}}
persistence:
  data:
    size: {{ index $v "dataSize" | quote }}
    {{- if index $v "storageClassName" }}
    storageClassName: {{ index $v "storageClassName" | quote }}
    {{- end }}
  wal:
    size: {{ default "256Mi" (index $v "wal" "size" | default "") | quote }}
{{- end -}}

{{- define "tarantool-base-app.multicrManifests" -}}
{{- $root := . -}}
{{- $v := dict "root" $root -}}
{{- include "tarantool-base-app.resolveRoles" $v -}}
{{- $name := include "tarantool-base-app.name" $root -}}
{{- $passSecret := include "tarantool-base-app.clientPasswordSecretName" $root -}}
{{- $scaleDown := .Values.scaleDownPolicy | default "Forbid" -}}
apiVersion: tarantool.example.org/v1alpha1
kind: TdbCluster
metadata:
  {{- include "tarantool-base-app.multicrObjectMeta" $root | nindent 2 }}
spec:
  image:
    repository: {{ include "tarantool-base-app.imageRepository" $root | quote }}
    tag: {{ $root.Values.image.tag | quote }}
  credentialsSecret: {{ $passSecret | quote }}
  {{- with $root.Values.credentials }}
  credentials:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- include "tarantool-base-app.multicrConfigStorage" $root | nindent 2 }}
  {{- if $root.Values.jobsImage }}
  jobsImage: {{ $root.Values.jobsImage | quote }}
  {{- end }}
  {{- if $root.Values.tls.enabled }}
  tls:
    enabled: true
    {{- if $root.Values.tls.existingSecret }}
    existingSecret: {{ $root.Values.tls.existingSecret | quote }}
    {{- end }}
  {{- end }}
  {{- if eq (include "tarantooldb.trustBundleEnabled" $root | toString) "true" }}
  trustBundle:
    name: {{ include "tarantooldb.trustBundleSecretName" $root | quote }}
  {{- end }}
  {{- include "tarantool-base-app.configSpec" (dict "config" $root.Values.config "indent" 2) }}
  {{- with $root.Values.spaces }}
  spaces:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $root.Values.tcm }}
  {{- if .enabled }}
  tcm:
    {{- omit . "enabled" | toYaml | nindent 4 }}
  {{- end }}
  {{- end }}
  {{- include "tarantool-base-app.multicrBackupSpec" $root | nindent 2 }}
---
apiVersion: tarantool.example.org/v1alpha1
kind: TdbStorage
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
apiVersion: tarantool.example.org/v1alpha1
kind: TdbRouters
metadata:
  name: routers
  namespace: {{ include "tarantool-base-app.namespace" $root | quote }}
  labels:
    {{- include "tarantool-base-app.labels" $root | nindent 4 }}
spec:
  clusterName: {{ $name | quote }}
  replicas: {{ index $v "routers" | int }}
  {{- with $root.Values.managedServices.router }}
  {{- if .enabled }}
  service:
    enabled: true
    type: {{ .type | default "ClusterIP" | quote }}
    {{- with .annotations }}
    annotations:
      {{- toYaml . | nindent 6 }}
    {{- end }}
  {{- end }}
  {{- end }}
  {{- include "tarantool-base-app.rolePodTemplate" (dict "v" $v "role" "router") | nindent 2 }}
{{- include "tarantool-base-app.multicrOpsManifests" (dict "root" $root "name" $name "apiGroup" "tarantool.example.org/v1alpha1" "restoreKind" "TdbRestore") }}
{{- end -}}
