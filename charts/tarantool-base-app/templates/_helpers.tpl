{{- define "tarantool-base-app.name" -}}
{{- .Values.name | default .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tarantool-base-app.chartName" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tarantool-base-app.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- include "tarantool-base-app.chartName" . -}}
{{- end -}}
{{- end -}}

{{/* Target namespace: values.namespace, else helm --namespace / Release.Namespace. */}}
{{- define "tarantool-base-app.namespace" -}}
{{- default .Release.Namespace .Values.namespace | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tarantool-base-app.labels" -}}
app.kubernetes.io/name: {{ .Values.app.name | default (include "tarantool-base-app.chartName" .) }}
app.kubernetes.io/instance: {{ include "tarantool-base-app.name" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- with .Values.labels }}
{{ toYaml . }}
{{- end }}
{{- end -}}

{{- define "tarantool-base-app.resourcePrefix" -}}
{{- if .Values.app.resourcePrefix -}}
{{- .Values.app.resourcePrefix -}}
{{- else if .Values.app.useFullnamePrefix -}}
{{- include "tarantool-base-app.fullname" . -}}
{{- else -}}
{{- include "tarantool-base-app.name" . -}}
{{- end -}}
{{- end -}}

{{/* Ops Jobs SA: explicit name, else {prefix}-jobs (never the operator SA). */}}
{{- define "tarantool-base-app.jobsServiceAccountName" -}}
{{- if .Values.jobsServiceAccount.name -}}
{{- .Values.jobsServiceAccount.name -}}
{{- else -}}
{{- printf "%s-jobs" (include "tarantool-base-app.resourcePrefix" .) -}}
{{- end -}}
{{- end -}}

{{/* Platform operator metadata domain (labels/annotations on Pods, Jobs, CR). */}}
{{- define "tarantool-base-app.platformDomain" -}}
tarantool.example.org
{{- end -}}

{{- define "tarantool-base-app.platformJobsServiceAccountAnnKey" -}}
{{- printf "%s/jobs-serviceaccount" (include "tarantool-base-app.platformDomain" .) -}}
{{- end -}}

{{/* Operator lifecycle + observability annotations on product cluster CRs. */}}
{{- define "tarantool-base-app.observabilityMetricsEnabled" -}}
{{- $obs := .Values.observability | default dict -}}
{{- $ms := .Values.managedServices | default dict -}}
{{- if or $obs.enabled (dig "metrics" "enabled" false $ms) -}}true{{- end -}}
{{- end -}}

{{- define "tarantool-base-app.observabilityServiceMonitorEnabled" -}}
{{- $obs := .Values.observability | default dict -}}
{{- $ms := .Values.managedServices | default dict -}}
{{- if dig "serviceMonitor" "enabled" false $ms -}}true
{{- else if $obs.enabled -}}
{{- if hasKey $obs "serviceMonitor" -}}
{{- if $obs.serviceMonitor -}}true{{- end -}}
{{- else -}}true{{- end -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-app.observabilityPrometheusRuleEnabled" -}}
{{- $obs := .Values.observability | default dict -}}
{{- $ms := .Values.managedServices | default dict -}}
{{- if dig "prometheusRule" "enabled" false $ms -}}true
{{- else if $obs.enabled -}}
{{- if hasKey $obs "prometheusRule" -}}
{{- if $obs.prometheusRule -}}true{{- end -}}
{{- else -}}true{{- end -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-app.platformLifecycleAnnotations" -}}
{{- $dom := include "tarantool-base-app.platformDomain" . -}}
{{- $obs := .Values.observability | default dict -}}
{{- $ms := .Values.managedServices | default dict -}}
{{- $legacySM := dig "serviceMonitor" dict $ms -}}
{{- if eq (include "tarantool-base-app.observabilityMetricsEnabled" .) "true" }}
{{ printf "%s/metrics-service" $dom }}: "true"
{{- end }}
{{- if and (eq (include "tarantool-base-app.observabilityMetricsEnabled" .) "true") (eq (include "tarantool-base-app.observabilityServiceMonitorEnabled" .) "true") }}
{{ printf "%s/service-monitor" $dom }}: "true"
{{- with coalesce $obs.interval $legacySM.interval }}
{{ printf "%s/service-monitor/interval" $dom }}: {{ . | quote }}
{{- end }}
{{- with coalesce $obs.scrapePath $legacySM.scrapePath }}
{{ printf "%s/service-monitor/path" $dom }}: {{ . | quote }}
{{- end }}
{{- end }}
{{- if and (eq (include "tarantool-base-app.observabilityMetricsEnabled" .) "true") (eq (include "tarantool-base-app.observabilityPrometheusRuleEnabled" .) "true") }}
{{ printf "%s/prometheus-rule" $dom }}: "true"
{{- end }}
{{- with .Values.primaryUpdateMethod }}
{{ printf "%s/primary-update-method" $dom }}: {{ . | quote }}
{{- end }}
{{- with .Values.pvcRetention }}
{{ printf "%s/pvc-retention" $dom }}: {{ . | quote }}
{{- end }}
{{- with .Values.scaleDownPolicy }}
{{ printf "%s/scale-down-policy" $dom }}: {{ . | quote }}
{{- end }}
{{- $podRecovery := .Values.podRecovery | default dict -}}
{{- if $podRecovery.enabled }}
{{ printf "%s/pod-recovery" $dom }}: "true"
{{- end }}
{{- $v := dict "root" . -}}
{{- include "tarantool-base-app.resolveRoles" $v -}}
{{- $eimg := index $v "etcdImg" -}}
{{- if and $eimg $eimg.repository }}
{{ printf "%s/etcd-image" $dom }}: {{ include "tarantool-base-app.etcdImageRef" . | quote }}
{{- end }}
{{- end -}}

{{- define "tarantool-base-app.etcdImageRef" -}}
{{- $v := dict "root" . -}}
{{- include "tarantool-base-app.resolveRoles" $v -}}
{{- $eimg := index $v "etcdImg" -}}
{{- $global := .Values.global | default dict -}}
{{- $reg := $global.imageRegistry | default "" -}}
{{- $repo := $eimg.repository -}}
{{- $tag := $eimg.tag | default "3.5.15" -}}
{{- if $reg -}}
{{- printf "%s/%s:%s" $reg $repo $tag -}}
{{- else -}}
{{- printf "%s:%s" $repo $tag -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-app.clientPasswordSecretName" -}}
{{- .Values.clientPasswordSecret.name | default (printf "%s-client-password" (include "tarantool-base-app.resourcePrefix" .)) -}}
{{- end -}}

{{/* App image repository with optional global.imageRegistry prefix. */}}
{{- define "tarantool-base-app.imageRepository" -}}
{{- $global := .Values.global | default dict -}}
{{- $reg := $global.imageRegistry | default "" -}}
{{- $repo := .Values.image.repository -}}
{{- if $reg -}}
{{- printf "%s/%s" $reg $repo -}}
{{- else -}}
{{- $repo -}}
{{- end -}}
{{- end -}}

