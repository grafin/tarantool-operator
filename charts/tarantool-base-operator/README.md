# tarantool-base-operator

Helm **library** chart (type `library`) — not installable on its own.

Provides shared `define` templates (`tarantool-base-operator.*`) for operator application charts:
helpers, ServiceAccount, ClusterRole/Binding, CRD install, manager Deployment, and webhook stack.

Add as a dependency in `Chart.yaml` and include from thin wrapper templates, e.g.
`{{- include "tarantool-base-operator.deployment" . }}`.

Run `make charts-deps` after changing this chart.
