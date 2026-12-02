# Build Go lifecycle operators (TDB / TQE / TCS) on RedOS 8.0c.
# Base images from CI images catalog (same pattern as kube-virt-ui):
#   https://infra.pages.gitlab.corp.mail.ru/common/ci-images/
#
# Build targets:
#   docker build -t tdb-operator:dev .
#   docker build --build-arg ENTRYPOINT=/tqe-manager -t tqe-operator:dev .
#   docker build --build-arg ENTRYPOINT=/tcs-manager -t tcs-operator:dev .
ARG DOCKER_REGISTRY_EXTERNAL=stage-registry.infra.devmail.ru/external
ARG GO_VERSION=1.26-redos8

FROM ${DOCKER_REGISTRY_EXTERNAL}/go-builder:${GO_VERSION} AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o /out/manager ./cmd/manager && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o /out/tqe-manager ./cmd/tqe-manager && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o /out/tcs-manager ./cmd/tcs-manager && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o /out/tdb-im ./cmd/instance-manager

ARG DOCKER_REGISTRY_EXTERNAL=stage-registry.infra.devmail.ru/external
FROM ${DOCKER_REGISTRY_EXTERNAL}/redos:8.0c

ARG ENTRYPOINT=/manager

RUN set -eux; \
  printf '%s\n' \
    '[mrsec]' \
    'name=mrsec (redos 8.0c)' \
    'baseurl=https://nexus.vkteam.ru/repository/yum-mrsec/redos/8.0c/mrsec/noarch/' \
    'enabled=1' \
    'gpgcheck=0' \
    'repo_gpgcheck=0' \
    'sslverify=1' \
    > /etc/yum.repos.d/mrsec.repo; \
  yum -y install ca-certificates ca-certificates-vk || yum -y install ca-certificates; \
  update-ca-trust extract || true; \
  rm -f /etc/yum.repos.d/mrsec.repo; \
  yum clean all; \
  rm -rf /var/cache/yum

COPY --from=builder /out/manager /manager
COPY --from=builder /out/tqe-manager /tqe-manager
COPY --from=builder /out/tcs-manager /tcs-manager
COPY --from=builder /out/tdb-im /tdb-im
RUN ln -sf "${ENTRYPOINT}" /run-manager

USER 65532:65532
ENTRYPOINT ["/run-manager"]
