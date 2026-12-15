# syntax=docker/dockerfile:1
# Backend image: one static binary on distroless, running as nonroot (spec 0001).
# Build: docker build --build-arg VERSION=$(git describe --always) -t omni .

FROM golang:1.27.5-bookworm AS build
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
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/omni ./cmd/omni

FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/Olmedo1996/omni" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.title="omni"
COPY --from=build /out/omni /omni
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/omni"]
CMD ["api"]
