package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
)

// Recording a call (spec 0069 part 3): the agent's browser mixes both voices and sends the
// recording in parts while the call lasts; once it ends, the browser says so (or the sweep
// notices the tab closed) and a job joins the parts into one audio, a note of the conversation.

// recordIfAsked marks a call answered now as recorded when its inbox records calls and the
// company can keep files, in the transaction of ctx.
func (s *Service) recordIfAsked(ctx context.Context, c domain.Call) (domain.Call, error) {
	if s.d.Recordings == nil || s.d.Recordings.MaxBytes() == 0 {
		return c, nil
	}
	set, _, err := s.d.Repo.Settings(ctx, c.InboxID)
	if err != nil || !set.Record {
		return c, err
	}
	return s.d.Repo.SetRecord(ctx, c.ID)
}

// RecordingType is the format of a recording from what the browser says it records
// ("audio/webm;codecs=opus"), "" when omni does not keep it.
func RecordingType(t string) string {
	t, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(t)), ";")
	if _, ok := domain.RecordingTypes[t]; ok {
		return t
	}
	return ""
}

// SaveRecordingPart keeps part n of the recording of the person's call. A part sent twice is
// kept once.
func (s *Service) SaveRecordingPart(ctx context.Context, id uuid.UUID, n int, contentType string, data []byte) error {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return err
	}
	ct := RecordingType(contentType)
	switch {
	case ct == "":
		return domain.ErrRecordingType
	case n < 0 || n >= domain.MaxParts || len(data) > domain.MaxPartBytes:
		return domain.ErrRecordingTooLarge
	case len(data) == 0:
		return domain.ErrRecordingType
	case s.d.Recordings == nil:
		return domain.ErrNotRecorded
	}
	limit := s.d.Recordings.MaxBytes()
	return s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		c, err := s.d.Repo.Call(ctx, id, true)
		if err != nil {
			return err
		}
		if c.AcceptedBy == nil || *c.AcceptedBy != a.UserID {
			return domain.ErrNotFound // only who is in the call records it
		}
		if !c.TakesParts(s.d.Clock.Now()) {
			return domain.ErrNotRecorded
		}
		if c.RecordingType != "" && c.RecordingType != ct {
			return domain.ErrRecordingType
		}
		if c.RecordingBytes+int64(len(data)) > limit {
			return domain.ErrRecordingTooLarge
		}
		_, _, err = s.d.Repo.AddRecordingPart(ctx, id, n, ct, data)
		return err
	})
}

// FinishRecording says the browser sent the last part of the recording of the person's call,
// once the call ended: omni joins the parts. Saying it again does nothing.
func (s *Service) FinishRecording(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		c, err := s.d.Repo.Call(ctx, id, true)
		if err != nil {
			return err
		}
		if c.AcceptedBy == nil || *c.AcceptedBy != a.UserID {
			return domain.ErrNotFound
		}
		switch {
		case !c.Record || c.Status.Live():
			return domain.ErrNotRecorded
		case c.Recording != domain.RecordingRecording:
			return nil // joined already, or nothing arrived
		}
		return s.finish(ctx, a.TenantID, c)
	})
}

// finish hands the recording of an ended call to the job that joins it, in the transaction
// of ctx.
func (s *Service) finish(ctx context.Context, tenant uuid.UUID, c domain.Call) error {
	if _, err := s.d.Repo.SetRecordingState(ctx, c.ID, domain.RecordingFinishing); err != nil {
		return err
	}
	return s.d.Jobs.Recording(ctx, tenant, c.ID)
}

// sweepRecordings joins the recordings of calls that ended a while ago and whose browser never
// said it was done (the tab closed), in the transaction of ctx.
func (s *Service) sweepRecordings(ctx context.Context, tenant uuid.UUID, now time.Time) error {
	open, err := s.d.Repo.OpenRecordings(ctx, now.Add(-domain.PartsAfterEnd), sweepBatch)
	if err != nil {
		return err
	}
	for _, c := range open {
		if err := s.finish(ctx, tenant, c); err != nil {
			return err
		}
	}
	return nil
}

// JoinRecording joins the parts of a call's recording into one audio and adds it to the
// conversation as a note (the job). The file is stored outside the transaction; the note, the
// transcription and the new state go in one, so a retry does not add a second note.
func (s *Service) JoinRecording(ctx context.Context, tenant, id uuid.UUID) error {
	ctx = tenantCtx(ctx, tenant)
	var c domain.Call
	var parts [][]byte
	var name string
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if c, err = s.d.Repo.Call(ctx, id, true); err != nil {
			return err
		}
		if c.Recording != domain.RecordingFinishing {
			return nil
		}
		if parts, err = s.d.Repo.RecordingParts(ctx, id); err != nil {
			return err
		}
		if len(parts) == 0 || c.AcceptedBy == nil || s.d.Recordings == nil {
			state := domain.RecordingEmpty
			if len(parts) > 0 {
				state = domain.RecordingFailed // nobody left to keep it as theirs
			}
			parts = nil
			return s.closeRecording(ctx, tenant, c, state)
		}
		var zone *time.Location
		if h, err := s.d.Hours.InboxHours(ctx, c.InboxID); err == nil {
			zone = h.Zone
		}
		name = domain.RecordingFilename(c, c.RecordingType, zone)
		return nil
	})
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil // the call is gone
	case err != nil || len(parts) == 0:
		return err
	}
	file, err := s.d.Recordings.Store(ctx, tenant, c.ConversationID, *c.AcceptedBy, name, bytes.NewReader(bytes.Join(parts, nil)))
	if errors.Is(err, domain.ErrRecordingTooLarge) || errors.Is(err, domain.ErrRecordingType) {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "calls: the recording could not be kept",
			slog.String("call_id", id.String()), slog.String("error", err.Error()))
		return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			c, err := s.d.Repo.Call(ctx, id, true)
			if err != nil || c.Recording != domain.RecordingFinishing {
				return err
			}
			return s.closeRecording(ctx, tenant, c, domain.RecordingFailed)
		})
	}
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Call(ctx, id, true)
		if err != nil || c.Recording != domain.RecordingFinishing {
			return err
		}
		if err := s.d.Recordings.Note(ctx, c.ConversationID, *c.AcceptedBy, file, "call-recording-"+c.ID.String()); err != nil {
			return err
		}
		set, _, err := s.d.Repo.Settings(ctx, c.InboxID)
		if err != nil {
			return err
		}
		if set.Transcribe {
			if err := s.d.Recordings.Transcribe(ctx, tenant, file); err != nil {
				return err
			}
		}
		return s.closeRecording(ctx, tenant, c, domain.RecordingDone)
	})
}

// closeRecording ends a recording in state and drops its parts, in the transaction of ctx.
func (s *Service) closeRecording(ctx context.Context, tenant uuid.UUID, c domain.Call, state domain.RecordingState) error {
	got, err := s.d.Repo.SetRecordingState(ctx, c.ID, state)
	if err != nil {
		return err
	}
	if err := s.d.Repo.DeleteRecordingParts(ctx, c.ID); err != nil {
		return err
	}
	return s.tell(ctx, tenant, got)
}
