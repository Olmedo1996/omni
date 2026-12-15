# syntax=docker/dockerfile:1
# Frontend image (spec 0025): the dashboard compiled once and served by Caddy. The proxy
# configuration is not baked in: deploy/compose/Caddyfile is mounted at /etc/caddy/Caddyfile.
# Build: docker build -t omni-web web/

# Static files: built once on the machine's own platform for every target platform.
FROM --platform=$BUILDPLATFORM node:26-bookworm-slim AS build
WORKDIR /web
ENV CI=true
# Behind a proxy that inspects TLS, pass its CA: docker build --secret id=ca,src=ca.crt
# (optional; without it nothing changes).
RUN --mount=type=secret,id=ca,required=false \
    if [ -f /run/secrets/ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/ca; fi; \
    npm install -g pnpm@12.21.0
COPY pnpm-lock.yaml pnpm-workspace.yaml package.json ./
COPY apps/dashboard/package.json apps/dashboard/
COPY packages/api-client/package.json packages/api-client/
COPY packages/ui/package.json packages/ui/
RUN --mount=type=cache,target=/root/.local/share/pnpm/store --mount=type=secret,id=ca,required=false \
    if [ -f /run/secrets/ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/ca; fi; \
    pnpm install --frozen-lockfile
COPY . .
RUN pnpm --filter @omni/dashboard build

FROM caddy:2.11-alpine
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/Olmedo1996/omni" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.title="omni-web"
COPY --from=build /web/apps/dashboard/dist /srv
