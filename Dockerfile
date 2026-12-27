# The production images, built from one multi-stage file: the default distroless image and a Debian
# trixie variant with a shell. Both share the Node and Go stages. The distroless stage is last, so that
# `docker build .` builds the default image and `--target trixie` the other one.
#
# The build stages run on the build platform and the Go compiler cross-compiles to the target, so a
# multi-platform build doesn't run Go or Node under QEMU. Only the Debian setup does.
#
# The build uses the development tools' versions, and Renovate moves each copy in the same pull request
# as the original (.github/renovate.json5): node and pnpm with mise.toml, golang with the toolchain
# line of go.mod.
#
# The base images are pinned to the digest of their multi-platform index, so a moved tag changes nothing
# by itself: their security fixes arrive only with Renovate's pull requests for the digests.

# The web UI, which the Go binary embeds. Mirrors the dependencies of `task ui:build` (gen:api, i18n
# and routes) and its build.
FROM --platform=$BUILDPLATFORM node:26.13.1@sha256:f8e5d4bb28fa55c74f1345166a082a10b7c68f22304350c1ce0d18358ae94996 AS ui
WORKDIR /src/ui
# Node 26 doesn't bundle pnpm.
# renovate: datasource=npm depName=pnpm
ARG PNPM_VERSION=12.21.0
RUN npm install --global --no-audit --no-fund pnpm@${PNPM_VERSION}
COPY ui/package.json ui/pnpm-lock.yaml ui/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY ui/ ./
# The OpenAPI document that `task ui:gen:api` generates the client from.
COPY app/testdata/openapi.json /src/app/testdata/openapi.json
# The Cedar schema that the policies feature imports.
COPY app/testdata/schema.json /src/app/testdata/schema.json
RUN pnpm run gen:api && pnpm run i18n && pnpm run routes && pnpm run build

# The server: a static binary with the web UI embedded.
FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# ui/dist is ignored by .dockerignore, so it only comes from the UI stage.
COPY --from=ui /src/ui/dist ./ui/dist
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -buildvcs=false -trimpath -tags webui \
    -ldflags "-s -w -X main.version=${VERSION}" -o /out/pkgsilo ./cmd/
# The storage directory, empty, which the runtime stages copy with its owner: the distroless one has no shell to
# create it.
RUN mkdir /out/storage

# The image for users who want a shell in the container. Like the distroless image, it runs as
# distroless's nonroot, so files see the same owner in both.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979 AS trixie
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 65532 nonroot \
    && useradd --uid 65532 --gid 65532 --no-create-home --home-dir /nonexistent --shell /bin/bash nonroot
ARG VERSION=dev
ARG REVISION=unknown
LABEL org.opencontainers.image.title="pkgsilo" \
      org.opencontainers.image.description="Self-hosted APT and DNF repositories" \
      org.opencontainers.image.source="https://github.com/s-schoen/pkgsilo" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"
COPY --from=build /out/pkgsilo /usr/local/bin/pkgsilo
# No VOLUME: an anonymous volume would lose the packages silently. Mount a named volume or a directory here.
COPY --from=build --chown=65532:65532 /out/storage /var/lib/pkgsilo
ENV STORAGE_DIR=/var/lib/pkgsilo
USER 65532:65532
EXPOSE 8080 9090
# No HEALTHCHECK: the distroless image has no shell or curl; probe GET /api/v1/health instead.
ENTRYPOINT ["/usr/local/bin/pkgsilo"]

# The default image: no shell, no package manager, non-root.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS distroless
ARG VERSION=dev
ARG REVISION=unknown
LABEL org.opencontainers.image.title="pkgsilo" \
      org.opencontainers.image.description="Self-hosted APT and DNF repositories" \
      org.opencontainers.image.source="https://github.com/s-schoen/pkgsilo" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"
COPY --from=build /out/pkgsilo /usr/local/bin/pkgsilo
# No VOLUME: an anonymous volume would lose the packages silently. Mount a named volume or a directory here.
COPY --from=build --chown=65532:65532 /out/storage /var/lib/pkgsilo
ENV STORAGE_DIR=/var/lib/pkgsilo
USER 65532:65532
EXPOSE 8080 9090
ENTRYPOINT ["/usr/local/bin/pkgsilo"]
