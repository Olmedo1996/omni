package httpx

import (
	"log/slog"
	"net/http"
)

// RequestErrorHandler answers 400 bad_request when the generated server cannot decode a
// request (invalid JSON, wrong parameter type). The decoder message is not echoed: it can
// quote the request body.
func RequestErrorHandler(w http.ResponseWriter, r *http.Request, _ error) {
	WriteError(w, r, slog.Default(), BadRequest("the request could not be decoded"))
}

// ResponseErrorHandler writes the error a strict handler returns. Handlers return an
// *Error (httpx.NotFound(), httpx.Validation(...)) for expected failures; anything else
// is a logged 500.
func ResponseErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		WriteError(w, r, logger, err)
	}
}
