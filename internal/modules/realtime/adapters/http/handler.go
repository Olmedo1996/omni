// Package http serves the WebSocket of the realtime gateway: GET /api/v1/realtime. It is
// outside the OpenAPI contract (the body is a socket); the session, the active company and
// the conversations.read permission authenticate it like any API route.
package http

import (
	"context"
	"errors"
	"log/slog"
	nethttp "net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/Olmedo1996/omni/internal/modules/realtime/app"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Timings of a connection.
const (
	// MaxAge forces the browser to reconnect, which re-checks the session and the
	// membership even if nothing else did (spec 0013 §5).
	MaxAge       = 30 * time.Minute
	PingEvery    = 30 * time.Second
	WriteTimeout = 5 * time.Second
	// ReadLimit: clients send nothing we read; a data frame closes the socket anyway.
	ReadLimit = 512
)

// Connector authorizes the request and opens the client of the hub for it.
type Connector interface {
	// Open authorizes the request (httpx errors as they are) and registers a client.
	Open(ctx context.Context, kick func(reason string)) (*app.Client, error)
	Close(c *app.Client)
}

// Handler serves GET /api/v1/realtime.
func Handler(conn Connector, publicOrigin string, logger *slog.Logger) nethttp.HandlerFunc {
	return handler(conn, &websocket.AcceptOptions{OriginPatterns: originPatterns(publicOrigin)}, logger)
}

// ProtocolHandler is Handler for a socket that names protocol among its subprotocols
// (the widget sends its token as a second one, since a browser cannot set headers on a
// WebSocket); the server answers with protocol.
func ProtocolHandler(conn Connector, origin, protocol string, logger *slog.Logger) nethttp.HandlerFunc {
	return handler(conn, &websocket.AcceptOptions{OriginPatterns: originPatterns(origin), Subprotocols: []string{protocol}}, logger)
}

func handler(conn Connector, opts *websocket.AcceptOptions, logger *slog.Logger) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		// Kick may run from another goroutine (the hub, the access refresh) at any moment,
		// even before the socket exists: it records the reason and closes if it can.
		var sock atomic.Pointer[websocket.Conn]
		var kicked atomic.Pointer[string]
		kick := func(reason string) {
			kicked.Store(&reason)
			if ws := sock.Load(); ws != nil {
				_ = ws.Close(websocket.StatusPolicyViolation, reason)
			}
		}
		client, err := conn.Open(r.Context(), kick)
		if err != nil {
			httpx.WriteError(w, r, logger, toHTTP(err))
			return
		}
		defer conn.Close(client)
		ws, err := websocket.Accept(w, r, opts)
		if err != nil {
			return // Accept already answered (403 for a foreign Origin)
		}
		defer func() { _ = ws.CloseNow() }()
		sock.Store(ws)
		if reason := kicked.Load(); reason != nil {
			_ = ws.Close(websocket.StatusPolicyViolation, *reason)
			return
		}
		ws.SetReadLimit(ReadLimit)
		serve(r.Context(), ws, client)
	}
}

func serve(ctx context.Context, ws *websocket.Conn, c *app.Client) {
	ctx = ws.CloseRead(ctx) // reads control frames; a data frame from the client closes the socket
	ctx, stop := context.WithTimeout(ctx, MaxAge)
	defer stop()
	ping := time.NewTicker(PingEvery)
	defer ping.Stop()
	write := func(f func(context.Context) error) bool {
		wctx, cancel := context.WithTimeout(ctx, WriteTimeout)
		defer cancel()
		return f(wctx) == nil
	}
	for {
		select {
		case <-ctx.Done():
			_ = ws.Close(websocket.StatusGoingAway, "reconnect")
			return
		case frame := <-c.Send:
			if !write(func(ctx context.Context) error { return ws.Write(ctx, websocket.MessageText, frame) }) {
				return
			}
		case <-ping.C:
			if !write(ws.Ping) {
				return
			}
		}
	}
}

// originPatterns allows the public origin of the application; without one only the same
// host as the request is accepted (the default of the library).
func originPatterns(publicOrigin string) []string {
	u, err := url.Parse(publicOrigin)
	if err != nil || u.Host == "" {
		return nil
	}
	return []string{u.Host}
}

func toHTTP(err error) error {
	var he *httpx.Error
	switch {
	case errors.As(err, &he):
		return he
	case errors.Is(err, app.ErrTooManyConnections):
		return httpx.NewError(nethttp.StatusTooManyRequests, "too_many_connections", "Too many open connections. Close another tab.")
	}
	return httpx.ServiceUnavailable(err)
}
