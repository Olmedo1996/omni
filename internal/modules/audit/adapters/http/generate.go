// Package http adapts the audit module to the HTTP API generated from the contract.
package http

//go:generate oapi-codegen -config cfg.yaml ../../../../../contracts/openapi/dist/openapi.yaml
