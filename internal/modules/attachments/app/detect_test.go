package app_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/attachments/app"
	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
)

func TestDetect(t *testing.T) {
	zipHead := []byte("PK\x03\x04\x14\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00word/document.xml")
	odt := append([]byte("PK\x03\x04\x14\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x08\x00\x00\x00"),
		[]byte("mimetypeapplication/vnd.oasis.opendocument.textPK")...)
	tests := []struct {
		name, file string
		head       []byte
		wantType   string
		wantKind   domain.Kind
		wantErr    error
	}{
		{"jpeg", "a.png", []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF"), "image/jpeg", domain.KindImage, nil},
		{"png", "a", []byte("\x89PNG\r\n\x1a\n0000"), "image/png", domain.KindImage, nil},
		{"webp", "s.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "image/webp", domain.KindImage, nil},
		{"heic", "f.heic", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00"), "image/heic", domain.KindImage, nil},
		{"mp4", "v.mp4", []byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00"), "video/mp4", domain.KindVideo, nil},
		{"m4a", "v.m4a", []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x02\x00"), "audio/mp4", domain.KindAudio, nil},
		{"3gp", "v.3gp", []byte("\x00\x00\x00\x18ftyp3gp4\x00\x00\x02\x00"), "video/3gpp", domain.KindVideo, nil},
		{"mov", "v.mov", []byte("\x00\x00\x00\x14ftypqt  \x00\x00\x02\x00"), "video/quicktime", domain.KindVideo, nil},
		{"ogg", "voice.oga", []byte("OggS\x00\x02\x00\x00"), "audio/ogg", domain.KindAudio, nil},
		{"webm video", "v.webm", []byte("\x1a\x45\xdf\xa3\x01\x00"), "video/webm", domain.KindVideo, nil},
		{"webm call recording", "llamada-2026-12-30-1015.weba", []byte("\x1a\x45\xdf\xa3\x01\x00"), "audio/webm", domain.KindAudio, nil},
		{"amr", "a.amr", []byte("#!AMR\n"), "audio/amr", domain.KindAudio, nil},
		{"mp3", "a.mp3", []byte("ID3\x03\x00\x00\x00"), "audio/mpeg", domain.KindAudio, nil},
		{"pdf", "x.exe", []byte("%PDF-1.7\n"), "application/pdf", domain.KindDocument, nil},
		{"csv", "data.CSV", []byte("a,b\n1,2\n"), "text/csv", domain.KindDocument, nil},
		{"text", "notes", []byte("hola\n"), "text/plain", domain.KindDocument, nil},
		{"docx", "carta.docx", zipHead, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", domain.KindDocument, nil},
		{"zip", "fotos.zip", zipHead, "application/zip", domain.KindArchive, nil},
		{"odt", "carta.odt", odt, "application/vnd.oasis.opendocument.text", domain.KindDocument, nil},
		{"xls", "libro.xls", []byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1\x00"), "application/vnd.ms-excel", domain.KindDocument, nil},
		{"ole unknown", "x.msi", []byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1\x00"), "", "", domain.ErrTypeNotAllowed},
		{"html", "page.txt", []byte("<!DOCTYPE html><html>"), "", "", domain.ErrTypeNotAllowed},
		{"svg", "a.svg", []byte("<?xml version=\"1.0\"?><svg"), "", "", domain.ErrTypeNotAllowed},
		{"exe", "a.exe", []byte("MZ\x90\x00\x03\x00\x00\x00"), "", "", domain.ErrTypeNotAllowed},
		{"empty", "a.txt", nil, "", "", domain.ErrEmpty},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ, kind, err := app.Detect(tt.head, tt.file)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantType, typ)
			require.Equal(t, tt.wantKind, kind)
		})
	}
}
