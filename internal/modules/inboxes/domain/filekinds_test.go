package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
)

func TestNormalizeFileKinds(t *testing.T) {
	got, ok := domain.NormalizeFileKinds([]string{"archive", "image", "image"})
	require.True(t, ok)
	require.Equal(t, []string{"image", "archive"}, got)

	got, ok = domain.NormalizeFileKinds(nil)
	require.True(t, ok)
	require.Empty(t, got)

	_, ok = domain.NormalizeFileKinds([]string{"exe"})
	require.False(t, ok)
}

func TestApply_IncomingFileKinds(t *testing.T) {
	s, err := domain.NewSettings("Ventas", nil, nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, domain.DefaultIncomingFileKinds(), s.IncomingFileKinds)

	kinds := []string{"document", "image"}
	out, changed, err := s.Apply(domain.Patch{IncomingFileKinds: &kinds})
	require.NoError(t, err)
	require.Equal(t, []string{"image", "document"}, out.IncomingFileKinds)
	require.Equal(t, []string{"incoming_file_kinds"}, changed)

	bad := []string{"zip"}
	_, _, err = s.Apply(domain.Patch{IncomingFileKinds: &bad})
	var verr *domain.ValidationError
	require.ErrorAs(t, err, &verr)
	require.Equal(t, "incoming_file_kinds", verr.Fields[0].Field)
}
