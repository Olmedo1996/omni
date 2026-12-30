package domain

import (
	"bytes"
	"path"
	"strings"
)

// SniffLen is how many leading bytes Detect needs.
const SniffLen = 512

// Detect returns the type and kind of a file from its first bytes (at most SniffLen) and
// its name. The name only tells apart files that share their first bytes (an Office
// document is a ZIP, a CSV is text); what the uploader declared is never trusted. A type
// outside the closed list of spec 0029 §5.3 is ErrTypeNotAllowed. sniffed is the WHATWG
// sniffing of head without parameters (the caller runs it: the domain knows no HTTP).
func Detect(head []byte, sniffed, filename string) (contentType string, kind Kind, err error) {
	if len(head) == 0 {
		return "", "", ErrEmpty
	}
	if len(head) > SniffLen {
		head = head[:SniffLen]
	}
	ext := strings.ToLower(path.Ext(filename))
	switch {
	case bytes.HasPrefix(head, []byte("#!AMR")):
		return "audio/amr", KindAudio, nil
	case len(head) >= 2 && head[0] == 0xFF && (head[1] == 0xF1 || head[1] == 0xF9):
		return "audio/aac", KindAudio, nil
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return isoMedia(string(head[8:12]))
	case bytes.HasPrefix(head, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}):
		// Old Office files share this container: the name tells which one it is.
		if t, ok := legacyOffice[ext]; ok {
			return t, KindDocument, nil
		}
		return "", "", ErrTypeNotAllowed
	case bytes.HasPrefix(head, []byte("PK\x03\x04")):
		return zipLike(head, ext)
	}
	switch t := sniffed; t {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return t, KindImage, nil
	case "audio/mpeg", "audio/wave":
		if t == "audio/wave" {
			t = "audio/wav"
		}
		return t, KindAudio, nil
	case "application/ogg":
		// Voice notes of WhatsApp and Telegram are Ogg/Opus.
		return "audio/ogg", KindAudio, nil
	case "video/webm":
		// A call omni recorded (spec 0069 part 3) is audio in WebM, named .weba.
		if ext == ".weba" {
			return "audio/webm", KindAudio, nil
		}
		return t, KindVideo, nil
	case "application/pdf":
		return t, KindDocument, nil
	case "text/plain":
		if ext == ".csv" {
			return "text/csv", KindDocument, nil
		}
		return "text/plain", KindDocument, nil
	}
	return "", "", ErrTypeNotAllowed
}

// isoMedia maps the major brand of an ISO base media file (MP4 family).
func isoMedia(brand string) (string, Kind, error) {
	switch brand {
	case "heic", "heix", "heim", "heis", "mif1", "msf1":
		return "image/heic", KindImage, nil
	case "M4A ", "M4B ":
		return "audio/mp4", KindAudio, nil
	case "qt  ":
		return "video/quicktime", KindVideo, nil
	case "3gp4", "3gp5", "3gp6", "3gp7", "3gs7", "3ge6", "3ge7", "3gg6":
		return "video/3gpp", KindVideo, nil
	}
	if strings.HasPrefix(brand, "3g") {
		return "video/3gpp", KindVideo, nil
	}
	// isom, iso2, mp41, mp42, avc1, dash, MSNV and the like are MP4.
	return "video/mp4", KindVideo, nil
}

// zipLike tells an Office or OpenDocument file from a plain ZIP. An OpenDocument file
// starts with an uncompressed "mimetype" entry naming its type.
func zipLike(head []byte, ext string) (string, Kind, error) {
	if len(head) > 38 && string(head[30:38]) == "mimetype" {
		rest := string(head[38:])
		for _, t := range []string{
			"application/vnd.oasis.opendocument.text",
			"application/vnd.oasis.opendocument.spreadsheet",
			"application/vnd.oasis.opendocument.presentation",
		} {
			if strings.HasPrefix(rest, t) && (len(rest) == len(t) || !isTypeChar(rest[len(t)])) {
				return t, KindDocument, nil
			}
		}
	}
	if t, ok := openXML[ext]; ok {
		return t, KindDocument, nil
	}
	return "application/zip", KindArchive, nil
}

func isTypeChar(c byte) bool { return c == '-' || c == '.' || (c >= 'a' && c <= 'z') }

var legacyOffice = map[string]string{
	".doc": "application/msword",
	".xls": "application/vnd.ms-excel",
	".ppt": "application/vnd.ms-powerpoint",
}

var openXML = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
}

// KindOfDeclared guesses the kind of a file a provider announces before it is downloaded
// (its declared type, or the provider's own media class). Used to refuse early a kind the
// inbox does not accept; the download still detects the real type.
func KindOfDeclared(declared, providerClass string) Kind {
	switch providerClass {
	case "image", "sticker":
		return KindImage
	case "audio", "voice":
		return KindAudio
	case "video", "video_note", "animation":
		return KindVideo
	}
	t := strings.ToLower(declared)
	switch {
	case strings.HasPrefix(t, "image/"):
		return KindImage
	case strings.HasPrefix(t, "audio/"):
		return KindAudio
	case strings.HasPrefix(t, "video/"):
		return KindVideo
	case t == "application/zip", t == "application/x-zip-compressed", strings.Contains(t, "rar"),
		strings.Contains(t, "7z"), strings.Contains(t, "tar"), strings.Contains(t, "gzip"):
		return KindArchive
	}
	return KindDocument
}

// DefaultFilename names a file that arrived without a name, as a WhatsApp photo or voice
// note does: its kind and the extension of its type, such as image.jpg. The panel and the
// widget show it, and a download saves it under it.
func DefaultFilename(kind Kind, contentType string) string {
	return string(kind) + extensions[contentType]
}

var extensions = map[string]string{
	"image/jpeg":                    ".jpg",
	"image/png":                     ".png",
	"image/gif":                     ".gif",
	"image/webp":                    ".webp",
	"image/heic":                    ".heic",
	"audio/amr":                     ".amr",
	"audio/aac":                     ".aac",
	"audio/mp4":                     ".m4a",
	"audio/mpeg":                    ".mp3",
	"audio/wav":                     ".wav",
	"audio/ogg":                     ".ogg",
	"audio/webm":                    ".weba",
	"video/mp4":                     ".mp4",
	"video/quicktime":               ".mov",
	"video/3gpp":                    ".3gp",
	"video/webm":                    ".webm",
	"application/pdf":               ".pdf",
	"text/plain":                    ".txt",
	"text/csv":                      ".csv",
	"application/zip":               ".zip",
	"application/msword":            ".doc",
	"application/vnd.ms-excel":      ".xls",
	"application/vnd.ms-powerpoint": ".ppt",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   ".docx",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         ".xlsx",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",
	"application/vnd.oasis.opendocument.text":                                   ".odt",
	"application/vnd.oasis.opendocument.spreadsheet":                            ".ods",
	"application/vnd.oasis.opendocument.presentation":                           ".odp",
}
