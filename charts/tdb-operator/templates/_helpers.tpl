{{- define "tdb-operator.name" -}}
{{- include "tarantool-base-operator.name" . -}}
{{- end -}}

{{- define "tdb-operator.fullname" -}}
{{- default .Chart.Name .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/* Target namespace: values.namespace, else helm --namespace / Release.Namespace. */}}
{{- define "tdb-operator.namespace" -}}
{{- default .Release.Namespace .Values.namespace | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tdb-operator.labels" -}}
{{- include "tarantool-base-operator.labels" . -}}
{{- end -}}

{{- define "tdb-operator.selectorLabels" -}}
app.kubernetes.io/name: {{ include "tdb-operator.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
control-plane: lifecycle-manager
{{- end -}}

{{- define "tdb-operator.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default "tarantooldb-operator-controller-manager" .Values.serviceAccount.name -}}
{{- else -}}
{{- required "serviceAccount.name required when create=false" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{/*
Resolve image ref: prefer .full, else optional imageRegistry + repository:tag.
If repository already looks like host/path (contains '.' or ':' before first '/'), skip prefix.
*/}}
{{- define "tdb-operator.resolveImage" -}}
{{- $full := index . "full" -}}
{{- $repo := index . "repository" -}}
{{- $tag := index . "tag" -}}
{{- $reg := index . "registry" -}}
{{- if $full -}}
{{- $full -}}
{{- else if and $reg $repo -}}
{{- $head := regexFind "^[^/]+" $repo -}}
{{- if or (contains "." $head) (contains ":" $head) (eq $head "localhost") -}}
{{- printf "%s:%s" $repo $tag -}}
{{- else -}}
{{- printf "%s/%s:%s" $reg $repo $tag -}}
{{- end -}}
{{- else -}}
{{- printf "%s:%s" $repo $tag -}}
{{- end -}}
{{- end -}}

{{- define "tdb-operator.image" -}}
{{- include "tdb-operator.resolveImage" (dict
  "full" .Values.image.full
  "repository" .Values.image.repository
  "tag" .Values.image.tag
  "registry" .Values.imageRegistry
) -}}
{{- end -}}

{{- define "tdb-operator.jobsImage" -}}
{{- include "tdb-operator.resolveImage" (dict
  "full" .Values.jobsImage.full
  "repository" .Values.jobsImage.repository
  "tag" .Values.jobsImage.tag
  "registry" .Values.imageRegistry
) -}}
{{- end -}}

{{/* Image with /tdb-im; empty Values → same as operator image (default-on IM). */}}
{{- define "tdb-operator.instanceManagerImage" -}}
{{- if and .Values.instanceManager .Values.instanceManager.image .Values.instanceManager.image.full -}}
{{- .Values.instanceManager.image.full -}}
{{- else if and .Values.instanceManager .Values.instanceManager.image .Values.instanceManager.image.repository -}}
{{- include "tdb-operator.resolveImage" (dict
  "full" ""
  "repository" .Values.instanceManager.image.repository
  "tag" .Values.instanceManager.image.tag
  "registry" .Values.imageRegistry
) -}}
{{- else -}}
{{- include "tdb-operator.image" . -}}
{{- end -}}
{{- end -}}

{{/* Trust bundle Secret in the operator namespace (manager outbound TLS). */}}
{{- define "tdb-operator.trustBundleSecretName" -}}
{{- if .Values.trustBundle.existingSecret -}}
{{- .Values.trustBundle.existingSecret -}}
{{- else -}}
{{- printf "%s-ca-certificate-bundle" (include "tdb-operator.fullname" .) -}}
{{- end -}}
{{- end -}}

{{- define "tdb-operator.trustBundleEnabled" -}}
{{- if or .Values.trustBundle.enabled .Values.trustBundle.existingSecret -}}true{{- end -}}
{{- end -}}

{{/* Last host:port component → containerPort (supports :8443 and 127.0.0.1:8080). */}}
{{- define "tdb-operator.metricsPort" -}}
{{- $addr := .Values.metrics.bindAddress | default ":8443" | toString -}}
{{- if contains ":" $addr -}}
{{- $addr | splitList ":" | last -}}
{{- else -}}
{{- $addr -}}
{{- end -}}
{{- end -}}

{{- define "tdb-operator.healthPort" -}}
{{- $addr := .Values.health.bindAddress | default ":8081" | toString -}}
{{- if contains ":" $addr -}}
{{- $addr | splitList ":" | last -}}
{{- else -}}
{{- $addr -}}
{{- end -}}
{{- end -}}

{{- define "tdb-operator.webhookServiceName" -}}
{{- include "tarantool-base-operator.webhookServiceName" . -}}
{{- end -}}

{{- define "tdb-operator.webhookSecretName" -}}
{{- include "tarantool-base-operator.webhookSecretName" . -}}
{{- end -}}

{{- define "tdb-operator.webhookCerts" -}}
{{- include "tarantool-base-operator.webhookCerts" . -}}
{{- end -}}

{{/* Namespaces for Secrets Role + --secret-namespaces. */}}
{{- define "tdb-operator.secretNamespaces" -}}
{{- $namespaces := .Values.rbac.secretNamespaces | default list -}}
{{- if eq (len $namespaces) 0 -}}
{{- $namespaces = list (include "tdb-operator.namespace" .) -}}
{{- end -}}
{{- join "," $namespaces -}}
{{- end -}}
