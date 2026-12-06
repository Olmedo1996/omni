package httpx

import (
	"log/slog"
	"net/http"
)

// RequestErrorHandler answers 400 problem+json when the generated server cannot decode a request.
func RequestErrorHandler(w http.ResponseWriter, _ *http.Request, _ error) {
	WriteProblem(w, http.StatusBadRequest)
}

// ResponseErrorHandler answers 500 problem+json when a strict handler returns an error.
// The error is logged; the client only sees the generic problem.
func ResponseErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		logger.ErrorContext(r.Context(), "handler error",
			slog.String("err", err.Error()),
			slog.String("request_id", RequestIDFrom(r.Context())))
		WriteProblem(w, http.StatusInternalServerError)
	}
}
