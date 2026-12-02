# App images from Customer Zone distro (tar.gz / rpm)

Official products ship **two** artifacts relevant to Docker:

| Artifact | Typical name | What to do |
|----------|--------------|------------|
| Prebuilt docker image | `*-docker-image-*.tar.gz` | `docker load -i …` (no rebuild) |
| Deploy package | `*-VERSION.linux.x86_64.tar.gz` / `.rpm` | **this directory** — wrap into an image |

Canonical product Dockerfiles (GitLab):

- TDB: `tarantool/tdb/tarantooldb` → `Dockerfile` + `make docker-image` (`FOR_DEPLOY_FILENAME=…`)
- TQE: `tarantool/tqe/message-queue` → `Dockerfile` (`--build-arg DIST=…tar.gz`)
- TCS: `tarantool/tcs/tcs` → usually `tt pack tgz` then `make build-docker` from **source**; below is a slim wrap of the packed `.tar.gz` for matrix

Customer Zone (login required):

- TDB 3.x: `…/packages/tarantooldb/release/for_deploy/linux/x86_64/3.x/`
- TQE: `…/packages/message-queue-ee/release/linux/x86_64/`
- TCS: `…/packages/` (column-store / `tarantool_column_store-*.tar.gz`)

Also: Confluence [Actual versions of products](https://confluence.vk.team/display/TE/Actual+versions+of+products).

## Build

```bash
# put distro next to the script (or pass path)
./test/matrix/distro/build.sh tdb /path/to/tarantooldb-3.2.0.linux.x86_64.tar.gz
./test/matrix/distro/build.sh tqe /path/to/message-queue-ee-v3.6.0.linux.x86_64.tar.gz
./test/matrix/distro/build.sh tcs /path/to/tarantool_column_store-1.3.1.x86_64.tar.gz

# RPM (extracts via rpm2cpio, then same Dockerfile)
./test/matrix/distro/build.sh tqe /path/to/message-queue-ee-v3.6.0.linux.x86_64.rpm
```

Outputs local tags used by matrix defaults / overrides:

| Product | Tag written |
|---------|-------------|
| tdb | `tarantooldb:<version>` and full gitlab path if `TAG_FULL=1` |
| tqe | `tarantool-queue:<version>` |
| tcs | `tarantool-columnstore:<version>` |

Override matrix:

```bash
export TCS_APP_IMAGE_REPOSITORY=tarantool-columnstore TCS_APP_TAG=1.3.1
export KUBE_CONTEXT=docker-desktop USE_LOCAL_OPERATOR=1
make e2e-matrix-one PKG=tcs RUN=Test_1x1
```

## Base image

Defaults match product recipes (RedOS UBI minimal mirrors on `registry.red-soft.ru` / gitlab ubi). Override:

```bash
BASE_IMAGE=busybox:1.36 ./test/matrix/distro/build.sh tdb ./tarantooldb-3.2.0.linux.x86_64.tar.gz
```

(Busybox is only for smoke; real runs need a glibc base with `tar`/`sh`.)
