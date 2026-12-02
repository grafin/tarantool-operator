# tarantool-base-app

Helm **library** chart (type `library`) — not installable on its own.

Provides shared `define` templates (`tarantool-base-app.*`) for cluster application charts:
naming/labels helpers, client password Secret, jobs RBAC.

Run `make charts-deps` after changing this chart.
