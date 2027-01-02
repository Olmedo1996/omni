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

// Spec 0054: what the AI reads from the files of a conversation: the words of an audio and
// what an image shows.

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

// readingKind is the reading a file takes: a transcript for an audio, an image reading for an
// image; "" for any other file.
func readingKind(f FileInfo) domain.ReadingKind {
	switch f.Kind {
	case "audio":
		return domain.ReadingTranscript
	case "image":
		return domain.ReadingImage
	}
	return ""
}

// featureOf is the feature, and so the model, of a kind of reading.
func featureOf(k domain.ReadingKind) domain.Feature {
	if k == domain.ReadingImage {
		return domain.FeatureVision
	}
	return domain.FeatureTranscription
}

// readable reports why a file cannot be read as kind, "" when it can.
func readable(f FileInfo, kind domain.ReadingKind) string {
	switch {
	case kind == "" || readingKind(f) != kind || f.ConversationID == nil:
		return domain.ReadingNotSupported
	case !f.Ready:
		return domain.ReadingFileMissing
	case kind == domain.ReadingTranscript && f.Size > domain.MaxAudioBytes:
		return domain.ReadingTooLarge
	case kind == domain.ReadingImage && !domain.ImageTypes[f.ContentType]:
		return domain.ReadingNotSupported
	case kind == domain.ReadingImage && f.Size > domain.MaxImageBytes:
		return domain.ReadingTooLarge
	}
	return ""
}

// RequestReading queues the reading of a file of a conversation the person may write in (an
// audio's transcript, an image's text), or again one that failed or was skipped. A reading done
// or in progress stays as it is.
func (s *Service) RequestReading(ctx context.Context, attachment uuid.UUID, kind domain.ReadingKind) (domain.Reading, error) {
	if kind != domain.ReadingTranscript && kind != domain.ReadingImage {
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
	if readable(f, kind) != "" {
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
		if _, ok := st.Models[featureOf(kind)]; !ok {
			return domain.ErrNotConfigured
		}
		by := a.UserID
		if err := s.queue(ctx, a.TenantID, f, kind, &by); err != nil {
			return err
		}
		out, err = s.d.Readings.GetReading(ctx, a.TenantID, attachment, kind)
		return err
	})
	return out, err
}

// queue makes the reading of f pending and queues its job, in the transaction of ctx.
func (s *Service) queue(ctx context.Context, tenant uuid.UUID, f FileInfo, kind domain.ReadingKind, by *uuid.UUID) error {
	id, queued, err := s.d.Readings.QueueReading(ctx, tenant, domain.Reading{
		ID: s.d.IDs.New(), AttachmentID: f.ID, ConversationID: *f.ConversationID, Kind: kind,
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

// FileReady hears, in the transaction of ctx, that a file of a message is ready: an audio or
// an image the customer sent is read when the company turned that on (spec 0054 §5.4).
func (s *Service) FileReady(ctx context.Context, tenant uuid.UUID, f FileInfo) error {
	kind := readingKind(f)
	if s.d.ReadingJobs == nil || !f.FromCustomer || readable(f, kind) != "" {
		return nil
	}
	st, err := s.d.Repo.Settings(ctx, tenant)
	if err != nil {
		return err
	}
	auto := st.AutoTranscribe
	if kind == domain.ReadingImage {
		auto = st.AutoReadImages
	}
	if _, ok := st.Models[featureOf(kind)]; !ok || !st.Enabled || !auto {
		return nil
	}
	return s.queue(ctx, tenant, f, kind, nil)
}

// TranscribeFile queues the transcript of an audio of a conversation, in the transaction of
// ctx, when the company's AI is on with a transcription model: the recording of a call whose
// inbox transcribes them (spec 0069 part 3). Anything else does nothing.
func (s *Service) TranscribeFile(ctx context.Context, tenant, attachment uuid.UUID) error {
	if s.d.Files == nil || s.d.ReadingJobs == nil {
		return nil
	}
	f, err := s.d.Files.File(ctx, tenant, attachment)
	if err != nil || readable(f, domain.ReadingTranscript) != "" {
		return err
	}
	st, err := s.d.Repo.Settings(ctx, tenant)
	if err != nil {
		return err
	}
	if _, ok := st.Models[domain.FeatureTranscription]; !ok || !st.Enabled {
		return nil
	}
	return s.queue(ctx, tenant, f, domain.ReadingTranscript, nil)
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
			// Spec 0066: what the AI read from a file is stored without sensitive data.
			if err := s.redact(ctx, &r.Text); err != nil {
				return err
			}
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

	feature := featureOf(r.Kind)
	var p plan
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		p, err = s.prepare(ctx, call{Feature: feature, TenantID: tenant, UserID: r.RequestedBy}, nil)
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
	if (r.Kind == domain.ReadingTranscript && p.model.Purpose != domain.PurposeAudio) ||
		(r.Kind == domain.ReadingImage && (p.model.Purpose != domain.PurposeChat || !p.model.Vision)) {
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
	if why := readable(f, r.Kind); why != "" {
		return finish(domain.ReadingSkipped, why)
	}
	c := call{
		Feature: feature, TenantID: tenant, UserID: r.RequestedBy, ConversationID: &r.ConversationID,
		IdempotencyKey: string(feature) + ":" + r.ID.String() + ":" + strconv.Itoa(r.Attempt),
	}
	var ans Answer
	if r.Kind == domain.ReadingImage {
		data, rerr := io.ReadAll(io.LimitReader(body, domain.MaxImageBytes+1))
		switch {
		case rerr != nil && r.Attempt < domain.ReadingAttempts:
			return s.retry(ctx, tenant, r)
		case rerr != nil:
			return finish(domain.ReadingFailed, domain.ReadingFileMissing)
		case len(data) > domain.MaxImageBytes:
			return finish(domain.ReadingSkipped, domain.ReadingTooLarge)
		}
		ans, err = s.run(ctx, c, p, domain.ImagePrompt, func(ctx context.Context, t Target) (Answer, error) {
			return s.d.LLM.ReadImage(ctx, t, ImageFile{Data: data, ContentType: f.ContentType})
		})
	} else {
		ans, err = s.run(ctx, c, p, "", func(ctx context.Context, t Target) (Answer, error) {
			a, err := s.d.LLM.Transcribe(ctx, t, AudioFile{Body: body, Filename: f.Filename, ContentType: f.ContentType, Size: f.Size})
			if err == nil && !a.Reported {
				a.AudioSeconds = domain.EstimateAudioSeconds(f.Size)
			}
			return a, err
		})
	}
	if reason := reasonOf(err); reason != "" {
		if retryable(reason) && r.Attempt < domain.ReadingAttempts {
			return s.retry(ctx, tenant, r)
		}
		return finish(domain.ReadingFailed, reason)
	}
	if err != nil {
		return err
	}
	r.ModelID = &p.model.ID
	if r.Kind == domain.ReadingImage {
		r.Text = domain.TrimImageText(ans.Text)
		if r.Text == "" {
			return finish(domain.ReadingSkipped, domain.ReadingNoContent)
		}
	} else {
		r.Text, r.Language, r.Seconds = domain.TrimTranscript(ans.Text), ans.Language, ans.AudioSeconds
		if r.Text == "" {
			return finish(domain.ReadingSkipped, domain.ReadingEmpty)
		}
	}
	s.d.Logger.InfoContext(ctx, "file read", slog.String("tenant_id", tenant.String()), slog.String("kind", string(r.Kind)),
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

// transcript reads the conversation for a prompt, in the transaction of ctx, with what the AI
// read from its audios and images (spec 0054 §5.7).
func (s *Service) transcript(ctx context.Context, conversation uuid.UUID, limit int) (domain.Transcript, error) {
	t, err := s.d.Conversations.Transcript(ctx, conversation, limit)
	if err != nil || s.d.Readings == nil {
		return t, err
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return t, nil
	}
	withFiles := false
	for _, l := range t.Lines {
		withFiles = withFiles || len(l.Files) > 0
	}
	if !withFiles {
		return t, nil
	}
	rs, err := s.d.Readings.ConversationReadings(ctx, tenant, conversation)
	if err != nil {
		return domain.Transcript{}, err
	}
	return domain.WithReadings(t, rs), nil
}

// RedactFunc hides sensitive data in the texts in place with rules already read, and returns the
// kinds it found (spec 0066 §4.6).
type RedactFunc func(plain []*string, html []*string) []string

// ReviewPage is one batch of the history review: the last reading read (nil when none was
// left), how many were read and how many changed.
type ReviewPage struct {
	Last             *uuid.UUID
	Scanned, Changed int
}

// StoredReading is a reading as the history review reads it.
type StoredReading struct {
	ID   uuid.UUID
	Text string
}

// ReadingReview is the persistence the history review needs, in the transaction of ctx.
type ReadingReview interface {
	// ReviewReadings reads and holds the next limit readings after after (from the first when nil).
	ReviewReadings(ctx context.Context, tenant uuid.UUID, after *uuid.UUID, limit int) ([]StoredReading, error)
	SetReviewedReading(ctx context.Context, tenant, id uuid.UUID, text string) error
}

// ReviewReadings hides, with redact, what the rules find in the text the AI read from the next
// limit files after after (spec 0066 §4.6), in the transaction of ctx.
func (s *Service) ReviewReadings(ctx context.Context, tenant uuid.UUID, after *uuid.UUID, limit int, redact RedactFunc) (ReviewPage, error) {
	rr, ok := s.d.Readings.(ReadingReview)
	if !ok {
		return ReviewPage{}, nil
	}
	rows, err := rr.ReviewReadings(ctx, tenant, after, limit)
	if err != nil || len(rows) == 0 {
		return ReviewPage{}, err
	}
	last := rows[len(rows)-1].ID
	page := ReviewPage{Last: &last, Scanned: len(rows)}
	for _, r := range rows {
		text := r.Text
		redact([]*string{&text}, nil)
		if text == r.Text {
			continue
		}
		if err := rr.SetReviewedReading(ctx, tenant, r.ID, text); err != nil {
			return ReviewPage{}, err
		}
		page.Changed++
	}
	return page, nil
}
