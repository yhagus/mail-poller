# Builds the service, with the dashboard in it, into a small image that runs as a
# non-root user. From a clone of the repository:
#
#	docker build -t mail-poller .
#
# Base images are pinned by digest, with their tag in the comment above.

# The dashboard, which is the same for every platform.
# oven/bun:1.4.5-alpine, the version in web/package.json
FROM --platform=$BUILDPLATFORM oven/bun@sha256:da816670775f4c2b4e990b6b1847cf5540dcdc721a42033dd331ce7a88ba6a3b AS dashboard
WORKDIR /src
COPY web web
COPY internal/dashboard/dist internal/dashboard/dist
WORKDIR /src/web
RUN --mount=type=cache,target=/root/.bun/install/cache \
    bun install --frozen-lockfile && bun run build

# golang:1.26.12-alpine
FROM --platform=$BUILDPLATFORM golang@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS binary
WORKDIR /src
COPY go.mod go.sum main.go ./
COPY internal internal
COPY --from=dashboard /src/internal/dashboard/dist internal/dashboard/dist
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/mail-poller .
RUN mkdir /out/data

# This image has the system's certificate authorities, and no shell or other programs.
# gcr.io/distroless/static-debian13:nonroot
FROM gcr.io/distroless/static-debian13@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY LICENSE /
COPY --from=binary /out/mail-poller /usr/local/bin/mail-poller
# A new named volume takes over the owner of this folder.
COPY --from=binary --chown=65532:65532 /out/data /data
USER 65532:65532
ENV MAIL_POLLER_LISTEN_ADDR=:8080 MAIL_POLLER_DATA_PATH=/data/mail-poller.db
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/mail-poller"]
