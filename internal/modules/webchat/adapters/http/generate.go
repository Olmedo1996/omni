// Package http adapts the web widget to HTTP: the panel endpoints generated from the
// contract (tag "webchat") and the public widget API, which is outside the contract because
// it lives on the widget's own origin (spec 0028 §7).
package http

//go:generate oapi-codegen -config cfg.yaml ../../../../../contracts/openapi/dist/openapi.yaml
