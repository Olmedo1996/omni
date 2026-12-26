package domain_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func TestDeliveryNeverGoesBack(t *testing.T) {
	order := []domain.Delivery{domain.DeliveryPending, domain.DeliverySent, domain.DeliveryDelivered, domain.DeliveryRead}
	for i, from := range order {
		for j, to := range order {
			if to == domain.DeliveryPending {
				continue
			}
			if got, want := from.CanAdvance(to), j > i; got != want {
				t.Errorf("%s -> %s = %v, want %v", from, to, got, want)
			}
		}
	}
}

func TestFailedOnlyBeforeDelivery(t *testing.T) {
	// Spec 0020 §5.4: a provider may report a failure after accepting the message (sent).
	for _, from := range []domain.Delivery{domain.DeliveryPending, domain.DeliveryUnknown, domain.DeliverySent} {
		if !from.CanAdvance(domain.DeliveryFailed) {
			t.Errorf("%s should fail", from)
		}
	}
	for _, from := range []domain.Delivery{domain.DeliveryDelivered, domain.DeliveryRead, domain.DeliveryFailed} {
		if from.CanAdvance(domain.DeliveryFailed) {
			t.Errorf("%s must not become failed", from)
		}
	}
	if domain.DeliveryFailed.CanAdvance(domain.DeliverySent) {
		t.Error("a failed message must not become sent")
	}
}

func TestValidateBody(t *testing.T) {
	for body, ok := range map[string]bool{"hi": true, "": false, "   \n": false, strings.Repeat("a", 20000): true, strings.Repeat("a", 20001): false} {
		if got := domain.ValidateBody(body) == nil; got != ok {
			t.Errorf("len %d: ok=%v want %v", len(body), got, ok)
		}
	}
	if domain.ValidateClientID("") == nil || domain.ValidateClientID(strings.Repeat("x", 101)) == nil || domain.ValidateClientID("c-1") != nil {
		t.Error("client id validation")
	}
}

func TestPermanentErrorIsPermanent(t *testing.T) {
	var err error = &domain.PermanentError{Code: "131047"}
	if !errors.Is(err, domain.ErrPermanentDelivery) {
		t.Error("a coded permanent failure must be ErrPermanentDelivery")
	}
}

func TestFileContentMapsKinds(t *testing.T) {
	cases := map[string]string{
		domain.ContentImage: domain.ContentImage,
		domain.ContentAudio: domain.ContentAudio,
		domain.ContentVideo: domain.ContentVideo,
		"archive":           domain.ContentDocument,
		"":                  domain.ContentDocument,
	}
	for kind, want := range cases {
		if got := domain.FileContent(kind); got != want {
			t.Errorf("FileContent(%q) = %q, want %q", kind, got, want)
		}
	}
}

func TestMessagePreviewFallsBackToContent(t *testing.T) {
	if got := domain.MessagePreview("hola", domain.ContentImage); got != "hola" {
		t.Errorf("text preview = %q", got)
	}
	if got := domain.MessagePreview("  ", domain.ContentImage); got != domain.ContentImage {
		t.Errorf("file preview = %q", got)
	}
}

func TestValidateContentAllowsEmptyTextWithFiles(t *testing.T) {
	if err := domain.ValidateContent("", 1); err != nil {
		t.Errorf("empty text with a file: %v", err)
	}
	if err := domain.ValidateContent("", 0); !errors.Is(err, domain.ErrInvalidMessage) {
		t.Errorf("empty text without files: %v", err)
	}
	if err := domain.ValidateContent("hola", domain.MaxFiles+1); !errors.Is(err, domain.ErrInvalidMessage) {
		t.Errorf("too many files: %v", err)
	}
	if err := domain.ValidateContent(strings.Repeat("a", domain.MaxBodyLen+1), 1); !errors.Is(err, domain.ErrInvalidMessage) {
		t.Errorf("long text with files: %v", err)
	}
}

func TestExcerpt(t *testing.T) {
	if got := domain.Excerpt("  hola\n\nqué   tal "); got != "hola qué tal" {
		t.Fatalf("excerpt = %q", got)
	}
	got := domain.Excerpt(strings.Repeat("a", domain.QuoteExcerptLen+10))
	if utf8.RuneCountInString(got) != domain.QuoteExcerptLen || !strings.HasSuffix(got, "…") {
		t.Fatalf("long excerpt = %q", got)
	}
}

func TestCanQuote(t *testing.T) {
	conv := uuid.New()
	note := domain.Message{ConversationID: conv, Kind: domain.KindNote}
	msg := domain.Message{ConversationID: conv, Kind: domain.KindMessage}
	switch {
	case !domain.CanQuote(domain.KindMessage, msg, conv):
		t.Fatal("a message quotes a message")
	case domain.CanQuote(domain.KindMessage, note, conv):
		t.Fatal("the contact never saw the note")
	case !domain.CanQuote(domain.KindNote, note, conv):
		t.Fatal("a note quotes a note")
	case domain.CanQuote(domain.KindNote, domain.Message{ConversationID: uuid.New()}, conv):
		t.Fatal("another conversation")
	}
}
