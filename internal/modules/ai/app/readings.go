package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Spec 0054: the transcription of the audios of a conversation.

// FileInfo is what a reading needs to know of a file of a conversation.
type FileInfo struct {
	ID             uuid.UUID
	ConversationID *uuid.UUID
	MessageID      *uuid.UUID
	// Kind is the attachments module's class: image, audio, video, document or archive.
	Kind        string
	Filename    string
	ContentType string
	Size        int64
	Ready       bool
	// FromCustomer: the contact sent it (a provider's file or a visitor's upload).
	FromCustomer bool
}

// Files is what readings need of the attachments module.
type Files interface {
	// File describes a file of the company, in the transaction of ctx; domain.ErrNotFound
	// when there is none.
	File(ctx context.Context, tenant, id uuid.UUID) (FileInfo, error)
	// Open reads a ready file, outside any transaction; Close the body.
	Open(ctx context.Context, tenant, id uuid.UUID) (FileInfo, io.ReadCloser, error)
}

// ReadingJobs queues the reading of a file in the transaction of ctx.
type ReadingJobs interface {
	EnqueueReading(ctx context.Context, tenant, reading uuid.UUID) error
}

// Messages announces, in the transaction of ctx, that a message changed: the panel reads its
// readings again.
type Messages interface {
	MessageChanged(ctx context.Context, message uuid.UUID) error
}

// ReadingRepository is the persistence of the readings, in the transaction of ctx.
type ReadingRepository interface {
	// QueueReading makes the reading pending: a new row, or a failed or skipped one when by
	// is a person. False when it is done, pending or running.
	QueueReading(ctx context.Context, tenant uuid.UUID, r domain.Reading, now time.Time) (uuid.UUID, bool, error)
	GetReading(ctx context.Context, tenant, attachment uuid.UUID, kind domain.ReadingKind) (domain.Reading, error)
	// ClaimReading takes a pending reading for one attempt; false when it is not there to take.
	ClaimReading(ctx context.Context, tenant, id uuid.UUID, now time.Time) (domain.Reading, bool, error)
	// FinishReading keeps the result of attempt r.Attempt if it still runs; false otherwise.
	FinishReading(ctx context.Context, tenant uuid.UUID, r domain.Reading, now time.Time) (bool, error)
	// RetryReading gives a running attempt back to the queue.
	RetryReading(ctx context.Context, tenant, id uuid.UUID, attempt int, now time.Time) error
	ConversationReadings(ctx context.Context, tenant, conversation uuid.UUID) ([]domain.Reading, error)
}

// UseFiles connects the attachments module and the reading jobs, wired after this module.
func (s *Service) UseFiles(f Files, j ReadingJobs, m Messages) {
	s.d.Files, s.d.ReadingJobs, s.d.Messages = f, j, m
}

var readingsMetric metric.Int64Counter

func init() {
	readingsMetric, _ = meter.Int64Counter("omni.ai_readings",
		metric.WithDescription("Readings of files by the AI (spec 0054), by kind and outcome."))
}

func readingOutcome(ctx context.Context, kind domain.ReadingKind, outcome string) {
	readingsMetric.Add(ctx, 1, metric.WithAttributes(attribute.String("kind", string(kind)), attribute.String("outcome", outcome)))
}

// transcribable reports why a file cannot be transcribed, "" when it can.
func transcribable(f FileInfo) string {
	switch {
	case f.Kind != "audio" || f.ConversationID == nil:
		return domain.ReadingNotSupported
	case !f.Ready:
		return domain.ReadingFileMissing
	case f.Size > domain.MaxAudioBytes:
		return domain.ReadingTooLarge
	}
	return ""
}

// RequestReading queues the transcription of a file of a conversation the person may write
// in, or again one that failed or was skipped. A reading done or in progress stays as it is.
func (s *Service) RequestReading(ctx context.Context, attachment uuid.UUID, kind domain.ReadingKind) (domain.Reading, error) {
	if kind != domain.ReadingTranscript {
		return domain.Reading{}, domain.ErrReadingNotSupported
	}
	if s.d.Files == nil || s.d.ReadingJobs == nil {
		return domain.Reading{}, domain.ErrNotConfigured
	}
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return domain.Reading{}, err
	}
	var f FileInfo
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		f, err = s.d.Files.File(ctx, a.TenantID, attachment)
		return err
	}); err != nil {
		return domain.Reading{}, err
	}
	if f.ConversationID == nil {
		return domain.Reading{}, domain.ErrNotFound
	}
	if _, _, err := s.d.Conversations.Access(ctx, *f.ConversationID); err != nil {
		return domain.Reading{}, err
	}
	if transcribable(f) != "" {
		return domain.Reading{}, domain.ErrReadingNotSupported
	}
	var out domain.Reading
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		st, err := s.d.Repo.Settings(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if !st.Enabled {
			return domain.ErrDisabled
		}
		if _, ok := st.Models[domain.FeatureTranscription]; !ok {
			return domain.ErrNotConfigured
		}
		by := a.UserID
		if err := s.queue(ctx, a.TenantID, f, &by); err != nil {
			return err
		}
		out, err = s.d.Readings.GetReading(ctx, a.TenantID, attachment, domain.ReadingTranscript)
		return err
	})
	return out, err
}

// queue makes the reading of f pending and queues its job, in the transaction of ctx.
func (s *Service) queue(ctx context.Context, tenant uuid.UUID, f FileInfo, by *uuid.UUID) error {
	id, queued, err := s.d.Readings.QueueReading(ctx, tenant, domain.Reading{
		ID: s.d.IDs.New(), AttachmentID: f.ID, ConversationID: *f.ConversationID, Kind: domain.ReadingTranscript,
		Status: domain.ReadingPending, RequestedBy: by,
	}, s.d.Clock.Now())
	if err != nil || !queued {
		return err
	}
	if err := s.d.ReadingJobs.EnqueueReading(ctx, tenant, id); err != nil {
		return err
	}
	return s.changed(ctx, f.MessageID)
}

func (s *Service) changed(ctx context.Context, message *uuid.UUID) error {
	if s.d.Messages == nil || message == nil {
		return nil
	}
	return s.d.Messages.MessageChanged(ctx, *message)
}

// FileReady hears, in the transaction of ctx, that a file of a message is ready: an audio the
// customer sent is transcribed when the company turned that on (spec 0054 §5.4).
func (s *Service) FileReady(ctx context.Context, tenant uuid.UUID, f FileInfo) error {
	if s.d.ReadingJobs == nil || !f.FromCustomer || transcribable(f) != "" {
		return nil
	}
	st, err := s.d.Repo.Settings(ctx, tenant)
	if err != nil {
		return err
	}
	if _, ok := st.Models[domain.FeatureTranscription]; !ok || !st.Enabled || !st.AutoTranscribe {
		return nil
	}
	return s.queue(ctx, tenant, f, nil)
}

// Readings lists what the AI read from the files of a conversation the person may write in.
func (s *Service) Readings(ctx context.Context, conversation uuid.UUID) ([]domain.Reading, error) {
	tenant, _, err := s.d.Conversations.Access(ctx, conversation)
	if err != nil {
		return nil, err
	}
	var out []domain.Reading
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		out, err = s.d.Readings.ConversationReadings(ctx, tenant, conversation)
		return err
	})
	return out, err
}

// retryable reports whether a failure of the provider may go away by itself.
func retryable(reason string) bool {
	switch reason {
	case domain.ReasonRateLimited, domain.ReasonTimeout, domain.ReasonUnavailable:
		return true
	}
	return false
}

// ErrRetryReading asks the job to try the reading again later.
var ErrRetryReading = errors.New("ai: reading will be tried again")

// Read does one attempt of a reading (the job). A reading that is not pending ends at once.
// A failure of the provider that may go away returns ErrRetryReading while attempts remain.
// It runs with the company of ctx, which must be the one of its args.
func (s *Service) Read(ctx context.Context, tenant, id uuid.UUID) error {
	if t, ok := ptenancy.TenantID(ctx); !ok || t != tenant {
		return domain.ErrJobTenantMismatch
	}
	if s.d.Files == nil {
		return nil
	}
	var r domain.Reading
	var ok bool
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		r, ok, err = s.d.Readings.ClaimReading(ctx, tenant, id, s.d.Clock.Now())
		return err
	}); err != nil || !ok {
		return err
	}
	finish := func(status domain.ReadingStatus, reason string) error {
		r.Status, r.Reason = status, reason
		readingOutcome(ctx, r.Kind, string(status))
		return s.d.Tx.WithTenant(context.WithoutCancel(ctx), func(ctx context.Context) error {
			done, err := s.d.Readings.FinishReading(ctx, tenant, r, s.d.Clock.Now())
			if err != nil || !done {
				return err
			}
			f, err := s.d.Files.File(ctx, tenant, r.AttachmentID)
			if errors.Is(err, domain.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			return s.changed(ctx, f.MessageID)
		})
	}

	var p plan
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		p, err = s.prepare(ctx, call{Feature: domain.FeatureTranscription, TenantID: tenant, UserID: r.RequestedBy}, nil)
		return err
	})
	if reason := domain.ReadingReason(err); reason != "" && !errors.Is(err, domain.ErrDailyLimit) {
		return finish(domain.ReadingSkipped, reason)
	}
	if errors.Is(err, domain.ErrDailyLimit) {
		// A person's button: the cap is theirs; the reading waits for them to ask again.
		return finish(domain.ReadingSkipped, "daily_limit")
	}
	if err != nil {
		return err
	}
	if p.model.Purpose != domain.PurposeAudio {
		return finish(domain.ReadingSkipped, domain.ReadingNotConfigured)
	}

	f, body, err := s.d.Files.Open(ctx, tenant, r.AttachmentID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return finish(domain.ReadingFailed, domain.ReadingFileMissing)
	case err != nil:
		if r.Attempt < domain.ReadingAttempts {
			return s.retry(ctx, tenant, r)
		}
		return finish(domain.ReadingFailed, domain.ReadingFileMissing)
	}
	defer func() { _ = body.Close() }()
	if why := transcribable(f); why != "" {
		return finish(domain.ReadingSkipped, why)
	}
	c := call{
		Feature: domain.FeatureTranscription, TenantID: tenant, UserID: r.RequestedBy, ConversationID: &r.ConversationID,
		IdempotencyKey: "transcription:" + r.ID.String() + ":" + strconv.Itoa(r.Attempt),
	}
	ans, err := s.run(ctx, c, p, "", func(ctx context.Context, t Target) (Answer, error) {
		a, err := s.d.LLM.Transcribe(ctx, t, AudioFile{Body: body, Filename: f.Filename, ContentType: f.ContentType, Size: f.Size})
		if err == nil && !a.Reported {
			a.AudioSeconds = domain.EstimateAudioSeconds(f.Size)
		}
		return a, err
	})
	if reason := reasonOf(err); reason != "" {
		if retryable(reason) && r.Attempt < domain.ReadingAttempts {
			return s.retry(ctx, tenant, r)
		}
		return finish(domain.ReadingFailed, reason)
	}
	if err != nil {
		return err
	}
	r.Text, r.Language, r.Seconds, r.ModelID = domain.TrimTranscript(ans.Text), ans.Language, ans.AudioSeconds, &p.model.ID
	if r.Text == "" {
		return finish(domain.ReadingSkipped, domain.ReadingEmpty)
	}
	s.d.Logger.InfoContext(ctx, "audio transcribed", slog.String("tenant_id", tenant.String()),
		slog.String("attachment_id", r.AttachmentID.String()), slog.Int("seconds", r.Seconds))
	return finish(domain.ReadingDone, "")
}

func (s *Service) retry(ctx context.Context, tenant uuid.UUID, r domain.Reading) error {
	if err := s.d.Tx.WithTenant(context.WithoutCancel(ctx), func(ctx context.Context) error {
		return s.d.Readings.RetryReading(ctx, tenant, r.ID, r.Attempt, s.d.Clock.Now())
	}); err != nil {
		return err
	}
	readingOutcome(ctx, r.Kind, "retry")
	return ErrRetryReading
}
