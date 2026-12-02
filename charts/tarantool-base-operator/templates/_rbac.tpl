{{- define "tarantool-base-operator.clusterRBAC" -}}
{{- if .Values.rbac.create }}
{{- $apiGroup := required "operator.apiGroup is required" .Values.operator.apiGroup -}}
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: {{ include "tarantool-base-operator.fullname" . }}
  labels:
    {{- include "tarantool-base-operator.labels" . | nindent 4 }}
rules:
  - apiGroups: [""]
    resources: [pods, services, endpoints, persistentvolumeclaims, configmaps, secrets, events, serviceaccounts]
    verbs: [get, list, watch, create, update, patch, delete]
  - apiGroups: [apps]
    resources: [deployments, statefulsets]
    verbs: [get, list, watch, create, update, patch, delete]
  - apiGroups: [batch]
    resources: [jobs, cronjobs]
    verbs: [get, list, watch, create, update, patch, delete]
  - apiGroups: [policy]
    resources: [poddisruptionbudgets]
    verbs: [get, list, watch, create, update, patch, delete]
  - apiGroups: [{{ $apiGroup | quote }}]
    resources: ["*"]
    verbs: [get, list, watch, create, update, patch, delete]
  - apiGroups: [coordination.k8s.io]
    resources: [leases]
    verbs: [get, list, watch, create, update, patch, delete]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: {{ include "tarantool-base-operator.fullname" . }}
  labels:
    {{- include "tarantool-base-operator.labels" . | nindent 4 }}
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: {{ include "tarantool-base-operator.fullname" . }}
subjects:
  - kind: ServiceAccount
    name: {{ include "tarantool-base-operator.serviceAccountName" . }}
    namespace: {{ include "tarantool-base-operator.namespace" . | quote }}
{{- end }}
{{- end -}}
