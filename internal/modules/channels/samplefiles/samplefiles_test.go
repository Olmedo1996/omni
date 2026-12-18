package samplefiles_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
)

func TestSamplesAreDetectedAsWhatTheySay(t *testing.T) {
	for _, k := range []string{samplefiles.Image, samplefiles.Document, samplefiles.Audio, samplefiles.Archive} {
		f, ok := samplefiles.For(k)
		require.True(t, ok, k)
		mt, _, err := attachments.Detect(f.Body, f.Filename)
		require.NoError(t, err, k)
		require.Equal(t, f.MimeType, mt, k)
	}
	_, ok := samplefiles.For("teleport")
	require.False(t, ok)
}
