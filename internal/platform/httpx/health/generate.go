// Package health serves the liveness (/healthz) and readiness (/readyz) probes.
package health

//go:generate oapi-codegen -config cfg.yaml ../../../../contracts/openapi/dist/openapi.yaml
