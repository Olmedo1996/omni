// Package http adapts satisfaction surveys to the HTTP API generated from the contract, and
// serves the public page's routes by hand.
package http

//go:generate oapi-codegen -config cfg.yaml ../../../../../contracts/openapi/dist/openapi.yaml
