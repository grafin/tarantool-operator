#!/usr/bin/env bash
# Build local app images from Customer Zone / for_deploy tar.gz or rpm.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
DISTRO_DIR="$(cd "$(dirname "$0")" && pwd)"
PLATFORM="${MATRIX_PULL_PLATFORM:-linux/amd64}"
BASE_IMAGE="${BASE_IMAGE:-}"

usage() {
  cat <<'EOF'
Usage: build.sh <tdb|tqe|tcs> <path-to.tar.gz|path-to.rpm> [image-tag-version]

Examples:
  ./test/matrix/distro/build.sh tcs ./tarantool_column_store-1.3.1.x86_64.tar.gz 1.3.1
  BASE_IMAGE=registry.red-soft.ru/ubi8/ubi-minimal:8.0.3-260804 \
    ./test/matrix/distro/build.sh tdb ./tarantooldb-3.2.0.linux.x86_64.tar.gz

Env:
  BASE_IMAGE   override Dockerfile base
  TAG_FULL=1   also tag gitlab-style repository path (TDB/TCS/TQE)
EOF
  exit 2
}

[[ $# -ge 2 ]] || usage
PRODUCT="$1"
SRC="$2"
VERSION="${3:-}"

[[ -f "$SRC" ]] || { echo "missing file: $SRC" >&2; exit 1; }
SRC="$(cd "$(dirname "$SRC")" && pwd)/$(basename "$SRC")"

guess_version() {
  local base
  base="$(basename "$1")"
  if [[ "$base" =~ ([0-9]+\.[0-9]+\.[0-9]+) ]]; then
    echo "${BASH_REMATCH[1]}"
    return
  fi
  if [[ "$base" =~ v([0-9]+\.[0-9]+\.[0-9]+) ]]; then
    echo "${BASH_REMATCH[1]}"
    return
  fi
  echo "dev"
}

VERSION="${VERSION:-$(guess_version "$SRC")}"

WORKDIR="$(mktemp -d "${TMPDIR:-/tmp}/matrix-distro.XXXXXX")"
cleanup() { rm -rf "$WORKDIR"; }
trap cleanup EXIT

PKG="$SRC"
case "$SRC" in
  *.rpm)
    command -v rpm2cpio >/dev/null || { echo "rpm2cpio required for rpm input" >&2; exit 1; }
    command -v cpio >/dev/null || { echo "cpio required for rpm input" >&2; exit 1; }
    echo "==> extract rpm → staging tar.gz"
    mkdir -p "$WORKDIR/root"
    (cd "$WORKDIR/root" && rpm2cpio "$SRC" | cpio -idm)
    # Heuristic: find product root and re-tar with expected top dir.
    case "$PRODUCT" in
      tdb)
        d="$(find "$WORKDIR/root" -type d -name tarantooldb | head -1)"
        [[ -n "$d" ]] || { echo "tarantooldb/ not in rpm" >&2; exit 1; }
        (cd "$(dirname "$d")" && tar -czf "$WORKDIR/pkg.tar.gz" "$(basename "$d")")
        ;;
      tqe)
        d="$(find "$WORKDIR/root" -type d -name message-queue-ee | head -1)"
        [[ -n "$d" ]] || d="$(find "$WORKDIR/root" -type d -name tarantool-message-queue | head -1)"
        [[ -n "$d" ]] || { echo "message-queue-ee/ not in rpm" >&2; exit 1; }
        # Dockerfile expects /message-queue-ee
        mkdir -p "$WORKDIR/stage"
        cp -a "$d" "$WORKDIR/stage/message-queue-ee"
        (cd "$WORKDIR/stage" && tar -czf "$WORKDIR/pkg.tar.gz" message-queue-ee)
        ;;
      tcs)
        d="$(find "$WORKDIR/root" -type d \( -name tarantool_column_store -o -name tarantool-columnstore \) | head -1)"
        [[ -n "$d" ]] || { echo "tarantool_column_store/ not in rpm" >&2; exit 1; }
        (cd "$(dirname "$d")" && tar -czf "$WORKDIR/pkg.tar.gz" "$(basename "$d")")
        ;;
    esac
    PKG="$WORKDIR/pkg.tar.gz"
    ;;
  *.tar.gz|*.tgz) ;;
  *) echo "unsupported input (want .tar.gz or .rpm): $SRC" >&2; exit 1 ;;
esac

build_args=()
[[ -n "$BASE_IMAGE" ]] && build_args+=(--build-arg "BASE_IMAGE=$BASE_IMAGE")

case "$PRODUCT" in
  tdb)
    cp "$PKG" "$WORKDIR/for_deploy.tar.gz"
    cp "$DISTRO_DIR/Dockerfile.tdb" "$WORKDIR/Dockerfile"
    tag_local="tarantooldb:${VERSION}"
    tag_full="registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb:${VERSION}"
    echo "==> docker build $tag_local (platform=$PLATFORM)"
    docker build --platform "$PLATFORM" \
      "${build_args[@]}" \
      --build-arg FOR_DEPLOY_FILENAME=for_deploy.tar.gz \
      -t "$tag_local" \
      -f "$WORKDIR/Dockerfile" \
      "$WORKDIR"
    ;;
  tqe)
    # ADD needs archive named as build-arg path relative to context
    cp "$PKG" "$WORKDIR/dist.tar.gz"
    cp "$DISTRO_DIR/Dockerfile.tqe" "$WORKDIR/Dockerfile"
    tag_local="tarantool-queue:${VERSION}"
    tag_full="registry-gitlab.corp.mail.ru/tarantool/cdc/v9/tarantool-cdc/message-queue-ee:v${VERSION}"
    # if version already has v prefix strip for local, keep full as-is when starts with v
    if [[ "$VERSION" == v* ]]; then
      tag_local="tarantool-queue:${VERSION}"
      tag_full="registry-gitlab.corp.mail.ru/tarantool/cdc/v9/tarantool-cdc/message-queue-ee:${VERSION}"
    fi
    echo "==> docker build $tag_local (platform=$PLATFORM)"
    docker build --platform "$PLATFORM" \
      "${build_args[@]}" \
      --build-arg DIST=dist.tar.gz \
      -t "$tag_local" \
      -f "$WORKDIR/Dockerfile" \
      "$WORKDIR"
    ;;
  tcs)
    cp "$PKG" "$WORKDIR/for_deploy.tar.gz"
    cp "$DISTRO_DIR/Dockerfile.tcs" "$WORKDIR/Dockerfile"
    tag_local="tarantool-columnstore:${VERSION}"
    tag_full="registry-gitlab.corp.mail.ru/tarantool/tcs/tcs/tarantool_column_store:release-${VERSION}"
    echo "==> docker build $tag_local (platform=$PLATFORM)"
    docker build --platform "$PLATFORM" \
      "${build_args[@]}" \
      --build-arg FOR_DEPLOY_FILENAME=for_deploy.tar.gz \
      -t "$tag_local" \
      -f "$WORKDIR/Dockerfile" \
      "$WORKDIR"
    ;;
  *) usage ;;
esac

echo "==> built $tag_local"
if [[ "${TAG_FULL:-0}" == "1" ]]; then
  docker tag "$tag_local" "$tag_full"
  echo "==> also tagged $tag_full"
fi
docker image inspect --format '{{.Id}} {{.RepoTags}} {{.Architecture}}' "$tag_local"
