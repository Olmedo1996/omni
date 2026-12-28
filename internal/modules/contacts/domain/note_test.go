package domain_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

func TestNormalizeNoteBody(t *testing.T) {
	got, err := domain.NormalizeNoteBody("  hola\n\nmundo  ")
	require.NoError(t, err)
	require.Equal(t, "hola\n\nmundo", got, "edges are trimmed, line breaks kept")

	_, err = domain.NormalizeNoteBody("  \n ")
	require.Error(t, err)
	_, err = domain.NormalizeNoteBody(strings.Repeat("a", 5001))
	require.Error(t, err)
	got, err = domain.NormalizeNoteBody(strings.Repeat("ñ", 5000))
	require.NoError(t, err)
	require.Len(t, []rune(got), 5000)
	_, err = domain.NormalizeNoteBody("a\x00b")
	require.Error(t, err)
}

func TestNotePermissions(t *testing.T) {
	author, other := uuid.New(), uuid.New()
	require.True(t, domain.CanEditNote(author, author))
	require.False(t, domain.CanEditNote(author, other), "only the author edits, not even an admin")
	require.True(t, domain.CanDeleteNote(author, author, false))
	require.False(t, domain.CanDeleteNote(author, other, false))
	require.True(t, domain.CanDeleteNote(author, other, true), "who may delete contacts deletes any note")
}

func TestNormalizeMemoryText(t *testing.T) {
	got, err := domain.NormalizeMemoryText("  Usa el plan\nPro  ")
	if err != nil || got != "Usa el plan Pro" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := domain.NormalizeMemoryText("   "); err == nil {
		t.Fatal("empty accepted")
	}
	if _, err := domain.NormalizeMemoryText(strings.Repeat("a", domain.MaxMemoryRunes+1)); err == nil {
		t.Fatal("too long accepted")
	}
	if _, err := domain.NormalizeMemoryText("a\x00b"); err == nil {
		t.Fatal("control character accepted")
	}
}
