{{- define "tarantool-base-app.jobsRBAC" -}}
{{- if .Values.jobsServiceAccount.create }}
{{- $jobsSA := include "tarantool-base-app.jobsServiceAccountName" . -}}
{{- $prefix := include "tarantool-base-app.resourcePrefix" . -}}
apiVersion: v1
kind: ServiceAccount
metadata:
  name: {{ $jobsSA | quote }}
  namespace: {{ include "tarantool-base-app.namespace" . | quote }}
  labels:
    {{- include "tarantool-base-app.labels" . | nindent 4 }}
    app.kubernetes.io/component: jobs
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: {{ $prefix }}-jobs
  namespace: {{ include "tarantool-base-app.namespace" . | quote }}
  labels:
    {{- include "tarantool-base-app.labels" . | nindent 4 }}
rules:
  - apiGroups: [""]
    resources: [pods]
    verbs: [get, list, watch, delete]
  - apiGroups: [batch]
    resources: [jobs]
    verbs: [get, list, watch, create, update, patch, delete]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: {{ $prefix }}-jobs
  namespace: {{ include "tarantool-base-app.namespace" . | quote }}
  labels:
    {{- include "tarantool-base-app.labels" . | nindent 4 }}
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: {{ $prefix }}-jobs
subjects:
  - kind: ServiceAccount
    name: {{ $jobsSA | quote }}
    namespace: {{ include "tarantool-base-app.namespace" . | quote }}
{{- end }}
{{- end -}}
