#!/bin/sh
set -eu
RESPONSE=$(curl -s "localhost:__PROBE_PORT____PROBE_PATH__")
while IFS= read -r needle; do
  [ -n "$needle" ] || continue
  echo "$RESPONSE" | grep -F "$needle" > /dev/null
done <<'NEEDLES'
__PROBE_NEEDLE_LINES__
NEEDLES
