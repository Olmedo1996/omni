// Command fakeai serves a fake AI provider for local trials (spec 0040 §11), so the AI can be
// tried without any provider account. Run omni with AI_ALLOW_PRIVATE_NETWORK=true, then in
// Settings → AI add a provider:
//
//   - kind "Compatible con OpenAI", address http://127.0.0.1:9095/v1, key sk-fake-omni-0000000000000000;
//   - or kind "Anthropic", address http://127.0.0.1:9095/anthropic/v1, same key;
//
// and a model named fake-chat (any name but "missing" works). To try failures:
//
//	curl -X POST localhost:9095/_fake/fail -d '{"status":429,"code":"insufficient_quota"}'   # no balance
//	curl -X POST localhost:9095/_fake/fail -d '{}'                                         # back to normal
//	curl -X POST localhost:9095/_fake/delay -d '{"seconds":40}'                            # longer than AI_TIMEOUT
//	curl localhost:9095/_fake/calls
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9095", "address to listen on")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	srv := &http.Server{Addr: *addr, Handler: aitest.New(), ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Info("fake AI provider listening", "addr", *addr, "openai_base_url", "http://"+*addr+"/v1",
		"anthropic_base_url", "http://"+*addr+"/anthropic/v1", "key", aitest.Key)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("fake AI provider stopped", "err", err)
		os.Exit(1)
	}
}
