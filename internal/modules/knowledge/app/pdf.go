package app

import (
	"context"
	"io"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
)

// PDFInput is an uploaded PDF: its file name, the body of the file, and for a new source the
// title (empty takes it from the file name) and whether it goes live.
type PDFInput struct {
	FileName string
	Title    string
	Publish  bool
	File     io.Reader
}

// readPDF takes the text of an upload outside any transaction; a file that is not a readable
// PDF with text is an invalid field "file".
func (s *Service) readPDF(ctx context.Context, in PDFInput) (PDFText, error) {
	if in.File == nil {
		return PDFText{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "file", Code: "required"}}}
	}
	t, failure, err := s.d.PDF.Text(ctx, in.File)
	if err != nil {
		return PDFText{}, err
	}
	pdfReads.Add(ctx, 1, resultAttr(failure))
	if failure != "" {
		return PDFText{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "file", Code: failure}}}
	}
	return t, nil
}

// CreatePDF adds a PDF to the knowledge base (spec 0041 part 3, ADR-0049): its text is taken
// before the transaction and kept as the body of the source; the file is not stored. A
// published PDF is cut into chunks by a job, like an article.
func (s *Service) CreatePDF(ctx context.Context, in PDFInput) (domain.Source, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Source{}, err
	}
	t, err := s.readPDF(ctx, in)
	if err != nil {
		return domain.Source{}, err
	}
	return s.create(ctx, a, domain.Fields{Kind: domain.KindPDF, Title: in.Title, Body: t.Text, FileName: in.FileName, Publish: in.Publish})
}

// ReplacePDF puts the text of another file in a PDF source at the version read; its title and
// status stay.
func (s *Service) ReplacePDF(ctx context.Context, id uuid.UUID, version int32, in PDFInput) (domain.Source, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Source{}, err
	}
	t, err := s.readPDF(ctx, in)
	if err != nil {
		return domain.Source{}, err
	}
	var out domain.Source
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.LockSource(ctx, id)
		if err != nil {
			return err
		}
		if cur.Kind != domain.KindPDF {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "kind", Code: "not_pdf"}}}
		}
		if cur.Version != version {
			return domain.ErrVersionConflict
		}
		f, err := domain.Fields{
			Kind: domain.KindPDF, Title: cur.Title, Body: t.Text, FileName: in.FileName, Publish: cur.Status == domain.StatusPublished,
		}.Normalize()
		if err != nil {
			return err
		}
		next := cur
		next.Body, next.FileName, next.UpdatedBy, next.UpdatedAt = f.Body, f.FileName, &a.UserID, s.now()
		if err := s.checkChunks(ctx, next); err != nil {
			return err
		}
		if out, err = s.d.Repo.UpdateSource(ctx, next, cur.Version); err != nil {
			return err
		}
		if err := s.d.Publisher.SourceChanged(ctx, out.ID); err != nil {
			return err
		}
		return s.queue(ctx, a.TenantID, out)
	})
	if err == nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "knowledge pdf replaced", slog.String("source_id", id.String()),
			slog.String("user_id", a.UserID.String()))
	}
	return out, err
}
