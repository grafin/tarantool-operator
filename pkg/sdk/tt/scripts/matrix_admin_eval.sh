#!/bin/sh
set -eu
test -n "$TT_ADMIN_CRED" || { echo "TT_ADMIN_CRED empty" >&2; exit 1; }
__TT_PATH__ connect __TT_SSL_ARGS__"admin:${TT_ADMIN_CRED}@__HOST__:3301" -f /dev/stdin
