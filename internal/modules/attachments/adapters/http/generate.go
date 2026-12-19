// Package http adapts the attachments module to HTTP (spec 0029 §7): uploads of the panel,
// opening and downloading files, and the limits the dashboard checks.
package http

//go:generate oapi-codegen -config cfg.yaml ../../../../../contracts/openapi/dist/openapi.yaml
