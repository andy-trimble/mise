# syntax=docker/dockerfile:1
# Multi-arch image for `mise serve`. The Go stage runs on the build machine and
# cross-compiles (pure Go, no cgo), so building for the Raspberry Pis needs no
# emulation:
#   docker buildx build --platform linux/arm64 -t mise .

FROM --platform=$BUILDPLATFORM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# The release version, for the startup log line (.git isn't in the build context).
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -X main.version=$VERSION" -o /out/mise ./cmd/mise \
 && mkdir -p /out/data

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/mise /mise
# /data must be writable by the nonroot user (uid 65532). In Kubernetes, also
# set securityContext.fsGroup: 65532 so a mounted volume is writable.
COPY --from=build --chown=65532:65532 /out/data /data
# The database lives on a volume. In Kubernetes, mount a ReadWriteOnce Ceph RBD
# PVC here, not CephFS or NFS (SQLite's WAL needs a local filesystem).
ENV MISE_DB=/data/mise.db MISE_ADDR=:8080
VOLUME /data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/mise"]
CMD ["serve"]
