// Package httpx holds the HTTP plumbing shared by every module: server lifecycle,
// request id, access log, panic recovery and problem+json errors.
package httpx

import (
	"encoding/json"
	"net/http"
)

// Problem is a minimal RFC 9457 body. Spec 0002 adds detail, instance, code and trace id
// without breaking these fields.
type Problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
}

// NewProblem returns a problem with type about:blank and the standard status text as title.
func NewProblem(status int) Problem {
	return Problem{Type: "about:blank", Title: http.StatusText(status), Status: status}
}

// WriteProblem writes an application/problem+json response.
func WriteProblem(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(NewProblem(status))
}
