# syntax=docker/dockerfile:1
# Backend image: one static binary on distroless, running as nonroot (spec 0001).
# Build: docker build --build-arg VERSION=$(git describe --always) -t omni .

FROM golang:1.27.4-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/omni ./cmd/omni

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/omni /omni
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/omni"]
CMD ["api"]
