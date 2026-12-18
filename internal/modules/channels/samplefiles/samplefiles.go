// Package samplefiles gives small, valid files for the provider fakes and the tests of
// spec 0029: a picture, a PDF, a voice note and a ZIP that omni's type detection accepts
// as what they are. Never use it with real data.
package samplefiles

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// File is a sample file.
type File struct {
	Body     []byte
	MimeType string
	Filename string
}

// The kinds of sample.
const (
	Image    = "image"
	Document = "document"
	Audio    = "audio"
	Archive  = "archive"
)

// For returns a sample of kind; ok is false for an unknown kind.
func For(kind string) (File, bool) {
	switch kind {
	case Image:
		return File{Body: picture(), MimeType: "image/png", Filename: "foto.png"}, true
	case Document:
		return File{Body: []byte(pdf), MimeType: "application/pdf", Filename: "presupuesto.pdf"}, true
	case Audio:
		return File{Body: ogg(), MimeType: "audio/ogg", Filename: "nota.ogg"}, true
	case Archive:
		return File{Body: archive(), MimeType: "application/zip", Filename: "fotos.zip"}, true
	}
	return File{}, false
}

// picture is a 64 x 64 PNG with a blue square on white.
func picture() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			c := color.RGBA{R: 255, G: 255, B: 255, A: 255}
			if x >= 16 && x < 48 && y >= 16 && y < 48 {
				c = color.RGBA{R: 37, G: 99, B: 235, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

const pdf = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n" +
	"2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
	"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]>>endobj\n" +
	"trailer<</Root 1 0 R>>\n%%EOF\n"

// ogg is the first page of an Ogg/Opus stream: enough for the type to be detected.
func ogg() []byte {
	b := []byte("OggS\x00\x02")
	b = append(b, make([]byte, 20)...)
	b = append(b, 1, 19)
	b = append(b, "OpusHead\x01\x01\x38\x01\x80\xbb\x00\x00\x00\x00\x00"...)
	return b
}

func archive() []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, _ := w.Create("leeme.txt")
	_, _ = f.Write([]byte("hola"))
	_ = w.Close()
	return b.Bytes()
}
