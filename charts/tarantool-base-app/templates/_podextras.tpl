{{/*
  Render PodExtrasSpec fields into CR YAML.
  Usage: {{- include "tarantool-base-app.podExtras" (dict "role" .Values.storage "indent" 6) }}
*/}}
{{- define "tarantool-base-app.podExtras" -}}
{{- $role := .role | default dict -}}
{{- $indent := .indent | default 2 -}}
{{- with $role.initContainers }}
initContainers:
{{ toYaml . | nindent $indent }}
{{- end }}
{{- with $role.containers }}
containers:
{{ toYaml . | nindent $indent }}
{{- end }}
{{- with $role.volumes }}
volumes:
{{ toYaml . | nindent $indent }}
{{- end }}
{{- with $role.volumeMounts }}
volumeMounts:
{{ toYaml . | nindent $indent }}
{{- end }}
{{- with $role.env }}
env:
{{ toYaml . | nindent $indent }}
{{- end }}
{{- end -}}
