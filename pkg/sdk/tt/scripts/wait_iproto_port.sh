#!/bin/sh
set -eu
until nc -z "__WAIT_HOST__" __WAIT_PORT__; do
  echo waiting
  sleep 5
done
