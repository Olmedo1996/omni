# syntax=docker/dockerfile:1
# Backend image: one static binary on distroless, running as nonroot (spec 0001).
# Build: docker build --build-arg VERSION=$(git describe --always) -t omni .

# The build runs on the machine's own platform and cross-compiles for the target one, so the
# arm64 image of a release needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
# Behind a proxy that inspects TLS, pass its CA: docker build --secret id=ca,src=ca.crt
# (optional; without it nothing changes).
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=secret,id=ca,required=false \
    if [ -f /run/secrets/ca ]; then export SSL_CERT_FILE=/run/secrets/ca; fi; go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
ARG VERSION=dev
ARG TARGETOS=linux TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/omni ./cmd/omni

# The web chat widget (spec 0028): frame page, assets and sdk.js, served by the API from
# WIDGET_ASSETS_DIR. Plain static files, so they are built once for every target platform.
FROM --platform=$BUILDPLATFORM node:26-bookworm-slim AS widget
WORKDIR /web
ENV CI=true
RUN --mount=type=secret,id=ca,required=false \
    if [ -f /run/secrets/ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/ca; fi; \
    npm install -g pnpm@12.21.0
COPY web/pnpm-lock.yaml web/pnpm-workspace.yaml web/package.json ./
COPY web/apps/widget/package.json apps/widget/
RUN --mount=type=cache,target=/root/.local/share/pnpm/store --mount=type=secret,id=ca,required=false \
    if [ -f /run/secrets/ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/ca; fi; \
    pnpm install --frozen-lockfile --filter @omni/widget
COPY web/tsconfig.base.json ./
COPY web/apps/widget apps/widget
RUN pnpm --filter @omni/widget build

FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/Olmedo1996/omni" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.title="omni"
COPY --from=build /out/omni /omni
COPY --from=widget /web/apps/widget/dist /widget
ENV WIDGET_ASSETS_DIR=/widget
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/omni"]
CMD ["api"]
