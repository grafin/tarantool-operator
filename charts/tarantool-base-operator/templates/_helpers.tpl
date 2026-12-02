{{- define "tarantool-base-operator.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tarantool-base-operator.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- include "tarantool-base-operator.name" . -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-operator.namespace" -}}
{{- default .Release.Namespace .Values.namespace -}}
{{- end -}}

{{- define "tarantool-base-operator.labels" -}}
app.kubernetes.io/name: {{ include "tarantool-base-operator.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- with .Values.commonLabels }}
{{ toYaml . }}
{{- end }}
{{- end -}}

{{- define "tarantool-base-operator.selectorLabels" -}}
app.kubernetes.io/name: {{ include "tarantool-base-operator.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- with .Values.operator.extraSelectorLabels }}
{{ toYaml . }}
{{- end }}
{{- end -}}

{{- define "tarantool-base-operator.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "tarantool-base-operator.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-operator.image" -}}
{{- if .Values.image.full -}}
{{- .Values.image.full -}}
{{- else if .Values.imageRegistry -}}
{{- printf "%s/%s:%s" .Values.imageRegistry .Values.image.repository .Values.image.tag -}}
{{- else -}}
{{- printf "%s:%s" .Values.image.repository .Values.image.tag -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-operator.jobsImage" -}}
{{- if .Values.jobsImage.full -}}
{{- .Values.jobsImage.full -}}
{{- else if .Values.imageRegistry -}}
{{- printf "%s/%s:%s" .Values.imageRegistry .Values.jobsImage.repository .Values.jobsImage.tag -}}
{{- else -}}
{{- printf "%s:%s" .Values.jobsImage.repository .Values.jobsImage.tag -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-operator.instanceManagerImage" -}}
{{- if and .Values.instanceManager .Values.instanceManager.image .Values.instanceManager.image.full -}}
{{- .Values.instanceManager.image.full -}}
{{- else if and .Values.instanceManager .Values.instanceManager.image .Values.instanceManager.image.repository -}}
{{- if .Values.imageRegistry -}}
{{- printf "%s/%s:%s" .Values.imageRegistry .Values.instanceManager.image.repository .Values.instanceManager.image.tag -}}
{{- else -}}
{{- printf "%s:%s" .Values.instanceManager.image.repository .Values.instanceManager.image.tag -}}
{{- end -}}
{{- else -}}
{{- include "tarantool-base-operator.image" . -}}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-operator.webhookServiceName" -}}
{{- printf "%s-webhook" (include "tarantool-base-operator.fullname" .) -}}
{{- end -}}

{{- define "tarantool-base-operator.webhookSecretName" -}}
{{- default (printf "%s-webhook-certs" (include "tarantool-base-operator.fullname" .)) .Values.webhook.secretName -}}
{{- end -}}

{{- define "tarantool-base-operator.webhookCerts" -}}
{{- $ns := include "tarantool-base-operator.namespace" . -}}
{{- $secretName := include "tarantool-base-operator.webhookSecretName" . -}}
{{- $svc := include "tarantool-base-operator.webhookServiceName" . -}}
{{- $existing := lookup "v1" "Secret" $ns $secretName -}}
{{- if and $existing $existing.data (index $existing.data "tls.crt") (index $existing.data "tls.key") -}}
caCert: {{ index $existing.data "ca.crt" | default (index $existing.data "tls.crt") }}
tlsCert: {{ index $existing.data "tls.crt" }}
tlsKey: {{ index $existing.data "tls.key" }}
{{- else -}}
{{- $cn := printf "%s.%s.svc" $svc $ns -}}
{{- $dns := concat (list $cn (printf "%s.%s.svc.cluster.local" $svc $ns)) (.Values.webhook.extraDNSNames | default list) -}}
{{- $ips := .Values.webhook.extraIPs | default list -}}
{{- $ca := genCA (printf "%s-webhook-ca" (include "tarantool-base-operator.fullname" .)) 3650 -}}
{{- $cert := genSignedCert $cn $ips $dns 365 $ca -}}
caCert: {{ $ca.Cert | b64enc }}
tlsCert: {{ $cert.Cert | b64enc }}
tlsKey: {{ $cert.Key | b64enc }}
{{- end -}}
{{- end -}}

{{- define "tarantool-base-operator.metricsPort" -}}
{{- $addr := .Values.metrics.bindAddress | default ":8080" | toString -}}
{{- if contains ":" $addr -}}
{{- $addr | splitList ":" | last -}}
{{- else -}}
{{- $addr -}}
{{- end -}}
{{- end -}}
