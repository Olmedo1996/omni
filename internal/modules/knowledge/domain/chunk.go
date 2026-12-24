package domain

import (
	"strings"
	"unicode/utf8"
)

// Chunks cuts a source into the pieces searches and the AI read: paragraphs are joined until
// about ChunkSize characters, a paragraph longer than that is cut at sentence or word ends, and
// each chunk after the first repeats the last Overlap characters of the one before. Each chunk
// starts with the title, so a piece about «48 h» still says it is about shipping.
func Chunks(title, body string) []string {
	title = strings.TrimSpace(title)
	var pieces []string
	for _, p := range paragraphs(body) {
		pieces = append(pieces, split(p, ChunkSize)...)
	}
	if len(pieces) == 0 {
		if title == "" {
			return nil
		}
		return []string{clip(title)}
	}
	var out []string
	var cur strings.Builder
	prev := ""
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		text := cur.String()
		head := title
		if tail := overlap(prev); tail != "" {
			head += "\n…" + tail
		}
		out = append(out, clip(head+"\n\n"+text))
		prev = text
		cur.Reset()
	}
	for _, p := range pieces {
		if cur.Len() > 0 && utf8.RuneCountInString(cur.String())+utf8.RuneCountInString(p) > ChunkSize {
			flush()
		}
		if cur.Len() > 0 {
			cur.WriteString("\n\n")
		}
		cur.WriteString(p)
	}
	flush()
	return out
}

func paragraphs(body string) []string {
	var out []string
	for _, p := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// split cuts a paragraph longer than size at the last sentence end, or else the last space,
// before size.
func split(p string, size int) []string {
	var out []string
	for utf8.RuneCountInString(p) > size {
		r := []rune(p)
		cut := -1
		for i := size; i > size/2; i-- {
			if (r[i-1] == '.' || r[i-1] == '?' || r[i-1] == '!') && r[i] == ' ' {
				cut = i
				break
			}
		}
		if cut < 0 {
			for i := size; i > size/2; i-- {
				if r[i] == ' ' {
					cut = i
					break
				}
			}
		}
		if cut < 0 {
			cut = size
		}
		out = append(out, strings.TrimSpace(string(r[:cut])))
		p = strings.TrimSpace(string(r[cut:]))
	}
	if p != "" {
		out = append(out, p)
	}
	return out
}

// overlap is the end of the previous chunk that the next one repeats, from a word start.
func overlap(prev string) string {
	r := []rune(prev)
	if len(r) <= Overlap {
		return ""
	}
	tail := string(r[len(r)-Overlap:])
	if i := strings.IndexByte(tail, ' '); i >= 0 {
		tail = tail[i+1:]
	}
	return strings.TrimSpace(tail)
}

func clip(s string) string {
	if r := []rune(s); len(r) > MaxChunkLen {
		return string(r[:MaxChunkLen])
	}
	return s
}
