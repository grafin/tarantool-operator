{{/*
  podTemplate.spec with role placement (global + per-role) and optional resources.
  Usage: {{- include "tarantool-base-app.rolePodTemplate" (dict "v" $v "role" "storage") }}
*/}}
{{- define "tarantool-base-app.rolePodTemplate" -}}
{{- $v := .v -}}
{{- $role := .role -}}
{{- $ns := index $v (printf "%sNS" $role) | default dict -}}
{{- $tol := index $v (printf "%sTol" $role) | default list -}}
{{- $aff := index $v (printf "%sAff" $role) | default dict -}}
{{- $res := index $v (printf "%sRes" $role) | default dict -}}
{{- $hasPlacement := or (not (empty $ns)) (not (empty $tol)) (not (empty $aff)) -}}
{{- $hasRes := not (empty $res) -}}
{{- if or $hasPlacement $hasRes -}}
podTemplate:
  spec:
{{- if not (empty $ns) }}
    nodeSelector:
{{ toYaml $ns | nindent 6 }}
{{- end }}
{{- if not (empty $tol) }}
    tolerations:
{{ toYaml $tol | nindent 6 }}
{{- end }}
{{- if not (empty $aff) }}
    affinity:
{{ toYaml $aff | nindent 6 }}
{{- end }}
{{- if $hasRes }}
    containers:
      - name: tarantool
        resources:
{{ toYaml $res | nindent 10 }}
{{- else if $hasPlacement }}
    containers:
      - name: tarantool
{{- end }}
{{- end -}}
{{- end -}}

{{/*
  Render podTemplate (RFC multi-CR) from role values.
  Usage: {{- include "tarantool-base-app.podTemplate" (dict "role" .Values.storage "indent" 4) }}
*/}}
{{- define "tarantool-base-app.podTemplate" -}}
{{- $role := .role | default dict -}}
{{- $indent := .indent | default 2 -}}
{{- if or $role.initContainers $role.containers $role.volumes $role.volumeMounts $role.env $role.volumeClaimTemplates }}
podTemplate:
{{- with $role.volumeClaimTemplates }}
  volumeClaimTemplates:
{{ toYaml . | nindent (add $indent 2) }}
{{- end }}
  spec:
{{- with $role.initContainers }}
    initContainers:
{{ toYaml . | nindent (add $indent 4) }}
{{- end }}
{{- with $role.containers }}
    containers:
{{ toYaml . | nindent (add $indent 4) }}
{{- end }}
{{- with $role.volumes }}
    volumes:
{{ toYaml . | nindent (add $indent 4) }}
{{- end }}
{{- with $role.volumeMounts }}
    volumeMounts:
{{ toYaml . | nindent (add $indent 4) }}
{{- end }}
{{- with $role.env }}
    env:
{{ toYaml . | nindent (add $indent 4) }}
{{- end }}
{{- end }}
{{- end -}}
