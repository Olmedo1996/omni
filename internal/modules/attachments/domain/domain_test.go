package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
)

func TestSanitizeFilename(t *testing.T) {
	require.Equal(t, "factura.pdf", domain.SanitizeFilename("C:\\Users\\ana\\factura.pdf"))
	require.Equal(t, "passwd", domain.SanitizeFilename("../../etc/passwd"))
	require.Equal(t, "ab.txt", domain.SanitizeFilename("a\r\n\"b.txt"))
	require.Equal(t, "", domain.SanitizeFilename(".."))
	long := domain.SanitizeFilename(strings.Repeat("x", 300) + ".pdf")
	require.Len(t, []rune(long), domain.MaxFilenameLen)
	require.True(t, strings.HasSuffix(long, ".pdf"))
}

func TestDefaultFilename(t *testing.T) {
	require.Equal(t, "image.jpg", domain.DefaultFilename(domain.KindImage, "image/jpeg"))
	require.Equal(t, "audio.ogg", domain.DefaultFilename(domain.KindAudio, "audio/ogg"))
	require.Equal(t, "document.docx", domain.DefaultFilename(domain.KindDocument,
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document"))
	require.Equal(t, "video", domain.DefaultFilename(domain.KindVideo, "video/unknown"))
}

func TestKindOfDeclared(t *testing.T) {
	require.Equal(t, domain.KindImage, domain.KindOfDeclared("", "sticker"))
	require.Equal(t, domain.KindAudio, domain.KindOfDeclared("audio/ogg; codecs=opus", ""))
	require.Equal(t, domain.KindArchive, domain.KindOfDeclared("application/zip", "document"))
	require.Equal(t, domain.KindDocument, domain.KindOfDeclared("application/pdf", "document"))
}
