package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// EmbedBatch is how many chunks one call embeds, and EmbedRounds how many calls one job makes
// before it queues itself again.
const (
	EmbedBatch  = 64
	EmbedRounds = 20
)

// Embed embeds the company's pending chunks with its embedding model, a batch at a time: it
// takes a batch no other job holds, calls the provider outside any transaction, and keeps a
// vector only if its chunk still has the same text. It stops when nothing is pending, the AI
// is not available (the hourly sweep tries again) or after EmbedRounds batches (it queues
// itself again). Two jobs of a company at once take different chunks.
func (s *Service) Embed(ctx context.Context, tenant uuid.UUID) error {
	if err := checkJob(ctx, tenant); err != nil {
		return err
	}
	for range EmbedRounds {
		var model uuid.UUID
		var batch []Pending
		if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			m, ok, err := s.d.Embedder.EmbeddingModel(ctx)
			if err != nil || !ok {
				return err
			}
			model = m
			batch, err = s.d.Repo.Claim(ctx, m, EmbedBatch, s.now())
			return err
		}); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		done, err := s.embedBatch(ctx, tenant, model, batch)
		if !done || err != nil {
			ids := make([]uuid.UUID, len(batch))
			for i, p := range batch {
				ids[i] = p.ID
			}
			if rerr := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error { return s.d.Repo.Release(ctx, ids) }); rerr != nil && err == nil {
				err = rerr
			}
			return err
		}
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error { return s.d.Enqueuer.EnqueueEmbed(ctx, tenant) })
}

// embedBatch embeds one claimed batch; done is false when the AI is not available now or the
// model changed meanwhile.
func (s *Service) embedBatch(ctx context.Context, tenant, model uuid.UUID, batch []Pending) (bool, error) {
	texts := make([]string, len(batch))
	key := sha256.New()
	key.Write([]byte(model.String()))
	for i, p := range batch {
		texts[i] = p.Content
		key.Write([]byte(p.Hash))
	}
	vectors, got, reason, err := s.d.Embedder.Embed(ctx, "kb:"+hex.EncodeToString(key.Sum(nil))[:48], texts)
	if err != nil {
		return false, err
	}
	if reason != "" {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "knowledge embeddings wait", slog.String("tenant_id", tenant.String()),
			slog.String("reason", reason), slog.Int("pending", len(batch)))
		return false, nil
	}
	if got != model || len(vectors) != len(batch) {
		return false, nil // the model changed meanwhile: the next job starts over with the new one
	}
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.now()
		for i, p := range batch {
			if err := s.d.Repo.SetEmbedding(ctx, p.ID, p.Hash, model, vectors[i], now); err != nil {
				return err
			}
		}
		return s.d.Publisher.SourceChanged(ctx, uuid.Nil)
	}); err != nil {
		return false, err
	}
	chunksEmbedded.Add(ctx, int64(len(batch)))
	return true, nil
}

// Sweep queues the embedding of every company that has chunks: after a new embedding model, a
// budget that was reached or a provider that failed, their pending chunks get embedded (the
// hourly job).
func (s *Service) Sweep(ctx context.Context) (int, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "knowledge embedding sweep lists the companies", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	queued := 0
	for _, t := range tenants {
		if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			// Only a company with an embedding model and chunks still without its embedding
			// has work: a job for any other would do nothing.
			model, ok, err := s.d.Embedder.EmbeddingModel(ctx)
			if err != nil || !ok {
				return err
			}
			if pending, err := s.d.Repo.HasPendingChunks(ctx, model); err != nil || !pending {
				return err
			}
			queued++
			return s.d.Enqueuer.EnqueueEmbed(ctx, t)
		}); err != nil {
			return queued, err
		}
	}
	return queued, nil
}

// trimQuery bounds a search.
func trimQuery(q string) string {
	q = strings.TrimSpace(q)
	if r := []rune(q); len(r) > 200 {
		q = string(r[:200])
	}
	return q
}
