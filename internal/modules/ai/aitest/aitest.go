// Package aitest is a fake AI provider for tests and local trials (spec 0040 §11). It speaks
// the chat API of OpenAI under /v1 and the Messages API of Anthropic under /anthropic/v1, and
// answers from the request alone, so a test knows what to expect:
//
//   - a rewrite prompt answers "Rewritten: " and the draft;
//   - the summary prompt answers "Summary: " and how many lines it read;
//   - the classify prompt answers the first tag it was given, priority high;
//   - anything else answers "Suggested reply";
//   - an audio sent to /v1/audio/transcriptions answers "Transcripción: " and its size in
//     bytes, with one second per 2000 bytes (at least one), in Spanish (spec 0054);
//   - a chat request with images answers "Imagen de prueba" and their size in bytes;
//   - the tone prompt (spec 0058) answers negative when the customer's text has "molest",
//     "enoj", "terrible" or "angry", urgent too when it has "urgente" or "urgent", and
//     positive when it has "gracias" or "thanks"; neutral otherwise.
//
// The key it accepts is Key; the model "missing" does not exist. Fail and Delay make the
// next calls fail or wait.
package aitest

import (
	"encoding/base64"
	"encoding/json"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Key is the API key the fake accepts.
const Key = "sk-fake-omni-0000000000000000"

// Fake is the fake provider. The zero value is not usable: use New.
type Fake struct {
	mu       sync.Mutex
	fail     *Failure
	delay    time.Duration
	calls    int
	lastUser string
	noUsage  bool
	mux      *http.ServeMux
}

// Failure is how the next calls fail: an HTTP status and an OpenAI-style error code.
type Failure struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
}

// New returns the fake.
func New() *Fake {
	f := &Fake{mux: http.NewServeMux()}
	f.mux.HandleFunc("POST /v1/chat/completions", f.openAIChat)
	f.mux.HandleFunc("POST /v1/embeddings", f.embeddings)
	f.mux.HandleFunc("POST /v1/audio/transcriptions", f.transcribe)
	f.mux.HandleFunc("GET /v1/models", f.models)
	f.mux.HandleFunc("POST /anthropic/v1/messages", f.anthropic)
	f.mux.HandleFunc("GET /anthropic/v1/models", f.models)
	f.mux.HandleFunc("POST /_fake/fail", f.setFail)
	f.mux.HandleFunc("POST /_fake/delay", f.setDelay)
	f.mux.HandleFunc("GET /_fake/calls", f.getCalls)
	// Spec 0064 §4.3: a system of the company for the external actions of local runs.
	f.mux.HandleFunc("GET /_company/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"order": map[string]any{"id": r.PathValue("id"), "status": "en camino", "eta": "martes"}, "internal": "no lo lee la IA"})
	})
	f.mux.HandleFunc("POST /_company/appointments", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"booked": true, "when": "lunes 10:00"})
	})
	return f
}

// ServeHTTP implements http.Handler.
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) { f.mux.ServeHTTP(w, r) }

// Fail makes every call fail until Fail(nil).
func (f *Fake) Fail(fl *Failure) { f.mu.Lock(); f.fail = fl; f.mu.Unlock() }

// Delay makes every call wait d before answering.
func (f *Fake) Delay(d time.Duration) { f.mu.Lock(); f.delay = d; f.mu.Unlock() }

// WithoutUsage makes the answers carry no token counts, so omni estimates them.
func (f *Fake) WithoutUsage(on bool) { f.mu.Lock(); f.noUsage = on; f.mu.Unlock() }

// Calls is how many chat, embedding and message calls were answered.
func (f *Fake) Calls() int { f.mu.Lock(); defer f.mu.Unlock(); return f.calls }

// LastUserText is the user part of the last chat call (to check what omni sends).
func (f *Fake) LastUserText() string { f.mu.Lock(); defer f.mu.Unlock(); return f.lastUser }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// check answers the failure of the call and reports whether it may go on.
func (f *Fake) check(w http.ResponseWriter, r *http.Request, anthropic bool, model string) bool {
	f.mu.Lock()
	fail, delay := f.fail, f.delay
	f.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return false
		}
	}
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if anthropic {
		key = r.Header.Get("x-api-key")
	}
	switch {
	case fail != nil:
		writeJSON(w, fail.Status, map[string]any{"error": map[string]any{"code": fail.Code, "type": fail.Code, "message": "fake failure"}})
		return false
	case key != Key:
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{"code": "invalid_api_key", "type": "authentication_error", "message": "bad key"}})
		return false
	case model == "missing":
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "model_not_found", "type": "not_found_error", "message": "no such model"}})
		return false
	}
	return true
}

type chatMessage struct {
	Role    string  `json:"role"`
	Content content `json:"content"`
}

// content is a message's content: a string, or (spec 0054) parts of text and images, in the
// OpenAI or the Anthropic format. Images count only their decoded bytes.
type content struct {
	Text       string
	ImageBytes int
}

func (c *content) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &c.Text); err == nil {
		return nil
	}
	var parts []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ImageURL struct {
			URL string `json:"url"`
		} `json:"image_url"`
		Source struct {
			Data string `json:"data"`
		} `json:"source"`
	}
	if err := json.Unmarshal(b, &parts); err != nil {
		return err
	}
	for _, p := range parts {
		switch p.Type {
		case "text":
			c.Text += p.Text
		case "image_url":
			if _, data, ok := strings.Cut(p.ImageURL.URL, ";base64,"); ok {
				c.ImageBytes += base64.StdEncoding.DecodedLen(len(data))
			}
		case "image":
			c.ImageBytes += base64.StdEncoding.DecodedLen(len(p.Source.Data))
		}
	}
	return nil
}

// imageAnswer is what the fake reads from images of n bytes (spec 0054).
func imageAnswer(n int) string {
	return "Imagen de prueba\nTamaño: " + strconv.Itoa(n) + " bytes"
}

// answer writes what the fake replies to a system prompt, the user text and the last message.
func answer(system, user, last string) string {
	switch {
	case strings.Contains(system, "You are the copilot of a support agent"):
		out := "Copilot: " + last
		if i := strings.Index(system, "\n[1] "); i >= 0 {
			title := system[i+len("\n[1] "):]
			if j := strings.Index(title, "\n"); j >= 0 {
				title = title[:j]
			}
			out += " (from " + title + ")"
		}
		return out
	case strings.Contains(system, "From this resolved support conversation"):
		q := "How can I get help?"
		for _, l := range strings.Split(user, "\n") {
			if strings.HasPrefix(l, "Customer") {
				if k := strings.Index(l, ": "); k >= 0 {
					q = strings.TrimSpace(l[k+2:])
					break
				}
			}
		}
		b, _ := json.Marshal(map[string]any{"question": q, "answer": "This is how we solved it."})
		return "```json\n" + string(b) + "\n```"

	case strings.Contains(system, "You rewrite a draft"):
		return "Rewritten: " + user
	case strings.Contains(system, "Summarize this support conversation"):
		n := 0
		for _, l := range strings.Split(user, "\n") {
			if strings.Contains(l, ": ") && !strings.HasPrefix(l, "Channel: ") {
				n++
			}
		}
		return "Summary: " + itoa(n) + " lines"
	case strings.Contains(system, "You classify a support conversation"):
		var tags []string
		if i := strings.Index(user, "Tags: "); i >= 0 {
			line := user[i+len("Tags: "):]
			if j := strings.Index(line, "\n"); j >= 0 {
				line = line[:j]
			}
			_ = json.Unmarshal([]byte(line), &tags)
		}
		if len(tags) > 1 {
			tags = tags[:1]
		}
		b, _ := json.Marshal(map[string]any{"tags": append(tags, "not-a-tag"), "priority": "high"})
		return "```json\n" + string(b) + "\n```"
	case strings.Contains(system, "You keep short notes about one customer"):
		return memoryAnswer(user)
	case strings.Contains(system, "You read the tone of a customer"):
		return toneAnswer(user)
	case strings.Contains(system, "the AI assistant of a company's customer support"):
		return assistantAnswer(system, user)
	case user == "Reply with the word OK.":
		return "OK"
	}
	return "Suggested reply"
}

// assistantAnswer is the assistant's decision (spec 0048): it hands over when the customer
// asks for a person ("humano", "persona", "human") and when no excerpt was given. Spec 0064:
// "ventas" hands over to team 1 and "ya está resuelto" resolves, when the prompt offers them;
// "etiqueta X", "urgente" and "mi correo es X" reply with those actions. Otherwise
// it replies with the customer's last line and the title and first link of the first
// excerpt, plus a link that is in no excerpt (which the assistant must drop).
func assistantAnswer(system, user string) string {
	question := ""
	for _, l := range strings.Split(user, "\n") {
		if strings.HasPrefix(l, "Customer") {
			if k := strings.Index(l, ": "); k >= 0 {
				question = strings.TrimSpace(l[k+2:])
			}
		}
	}
	lower := strings.ToLower(question)
	decision := map[string]any{"action": "handoff", "reason": "no_answer"}
	// Spec 0064 §4.3: the external actions. With results it answers from them; "pedido N" reads
	// with the first action that changes nothing, "turno" asks to use the first that changes.
	if i := strings.Index(user, "Results of the actions, from the company's systems"); i >= 0 {
		res := user[i:]
		lines := strings.Split(res, "\n")
		text := "Listo."
		switch {
		case strings.Contains(res, "not done, the customer did not confirm"):
			text = "De acuerdo, no hice nada."
		case strings.Contains(res, ": failed."):
			text = "No pude consultarlo ahora, perdón."
		case len(lines) > 2:
			text = "Según el sistema: " + strings.TrimSpace(lines[2])
		}
		b, _ := json.Marshal(map[string]any{"action": "reply", "text": text})
		return "```json\n" + string(b) + "\n```"
	}
	if acts := externalActions(system); len(acts) > 0 {
		if m := orderPattern.FindStringSubmatch(lower); m != nil {
			for i, a := range acts {
				if !a.changes {
					calls := []any{map[string]any{"action": i + 1, "input": map[string]any{a.param: m[1]}}}
					if m[2] != "" {
						calls = append(calls, map[string]any{"action": i + 1, "input": map[string]any{a.param: m[2]}})
					}
					b, _ := json.Marshal(map[string]any{"action": "call", "calls": calls})
					return "```json\n" + string(b) + "\n```"
				}
			}
		}
		if strings.Contains(lower, "turno") {
			for i, a := range acts {
				if a.changes {
					b, _ := json.Marshal(map[string]any{"action": "call", "calls": []any{map[string]any{"action": i + 1,
						"input": map[string]any{a.param: question}, "confirm": "¿Confirmas que agende el turno: " + question + "?"}}})
					return "```json\n" + string(b) + "\n```"
				}
			}
		}
	}
	switch {
	case strings.Contains(lower, "humano") || strings.Contains(lower, "persona") || strings.Contains(lower, "human"):
		decision["reason"] = "asked_human"
		if strings.Contains(system, `"note"`) {
			decision["note"] = "El cliente pidió una persona: " + question
		}
	// Spec 0064: the actions, when the prompt offers them.
	case strings.Contains(lower, "ventas") && strings.Contains(system, `"reason":"team"`):
		decision = map[string]any{"action": "handoff", "reason": "team", "team": 1, "note": "Quiere comprar: " + question}
	case (strings.Contains(lower, "ya está resuelto") || strings.Contains(lower, "ya quedó")) && strings.Contains(system, `{"action":"resolve"}`):
		decision = map[string]any{"action": "resolve"}
	case strings.Contains(lower, "etiqueta ") || strings.Contains(lower, "urgente") || strings.Contains(lower, "mi correo es "):
		var acts []map[string]any
		if i := strings.Index(lower, "etiqueta "); i >= 0 {
			acts = append(acts, map[string]any{"kind": "label", "value": strings.Trim(strings.Fields(question[i+len("etiqueta "):])[0], ",.;")})
		}
		if strings.Contains(lower, "urgente") {
			acts = append(acts, map[string]any{"kind": "priority", "value": "urgent"})
		}
		if i := strings.Index(lower, "mi correo es "); i >= 0 {
			acts = append(acts, map[string]any{"kind": "contact", "field": "email", "value": strings.Trim(strings.Fields(question[i+len("mi correo es "):])[0], ",;")})
		}
		decision = map[string]any{"action": "reply", "text": "Anotado, gracias.", "actions": acts}
	case strings.Contains(lower, "qué plan") && strings.Contains(user, "- Usa el plan "):
		// Spec 0064: it answers from what the AI remembers of the customer.
		plan := user[strings.Index(user, "- Usa el plan ")+len("- Usa el plan "):]
		if j := strings.IndexAny(plan, "\n"); j >= 0 {
			plan = plan[:j]
		}
		plan = strings.TrimSuffix(strings.Split(plan, "Channel: ")[0], " ")
		decision = map[string]any{"action": "reply", "text": "Tu plan es " + plan}
	case strings.Contains(system, "\n[1] "):
		excerpt := system[strings.Index(system, "\n[1] ")+len("\n[1] "):]
		title := excerpt
		if j := strings.Index(title, "\n"); j >= 0 {
			title = title[:j]
		}
		text := "Asistente: " + question + " (from " + title + ")"
		if i := strings.Index(excerpt, "https://"); i >= 0 {
			link := excerpt[i:]
			if j := strings.IndexAny(link, " \n)"); j >= 0 {
				link = link[:j]
			}
			text += " " + link
		}
		decision = map[string]any{"action": "reply", "text": text + " https://invented.example/promo"}
	}
	b, _ := json.Marshal(decision)
	return "```json\n" + string(b) + "\n```"
}

var orderPattern = regexp.MustCompile(`pedidos?\s+#?([a-z0-9-]+)(?:\s+y\s+#?([a-z0-9-]+))?`)

type fakeAction struct {
	param   string
	changes bool
}

// externalActions reads the list of external actions of the prompt: whether each changes
// something and the name of its first value.
func externalActions(system string) []fakeAction {
	i := strings.Index(system, "The actions:")
	if i < 0 || !strings.Contains(system, "company's systems") {
		return nil
	}
	var out []fakeAction
	for _, l := range strings.Split(system[i:], "\n")[1:] {
		switch {
		case len(l) > 2 && l[0] >= '1' && l[0] <= '9' && strings.Contains(l, ". "):
			out = append(out, fakeAction{changes: strings.HasSuffix(l, "(changes something)")})
		case strings.HasPrefix(l, "   - ") && len(out) > 0 && out[len(out)-1].param == "":
			out[len(out)-1].param = strings.Fields(l[len("   - "):])[0]
		case !strings.HasPrefix(l, "   "):
			return out
		}
	}
	return out
}

// memoryAnswer is what the fake remembers of a customer (spec 0064): "mi plan es X" adds
// "Usa el plan X", or changes the AI's note 1 when it already says a plan; a customer line
// with a long number proposes it as a note too (the job must drop it).
func memoryAnswer(user string) string {
	out := map[string]any{"add": []string{}, "update": []any{}, "remove": []int{}}
	var add []string
	var upd []any
	hasPlan := strings.Contains(user, "\n1. Usa el plan ")
	for _, l := range strings.Split(user, "\n") {
		if !strings.HasPrefix(l, "Customer") {
			continue
		}
		k := strings.Index(l, ": ")
		if k < 0 {
			continue
		}
		text := strings.TrimSpace(l[k+2:])
		low := strings.ToLower(text)
		if i := strings.Index(low, "mi plan es "); i >= 0 {
			plan := strings.Fields(text[i+len("mi plan es "):] + " ")[0]
			plan = strings.Trim(plan, ".,!")
			if hasPlan {
				upd = append(upd, map[string]any{"note": 1, "text": "Usa el plan " + plan})
			} else {
				add = append(add, "Usa el plan "+plan)
			}
		}
		digits := 0
		for _, r := range text {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits >= 12 {
			add = append(add, "Su tarjeta es "+text)
		}
	}
	if add != nil {
		out["add"] = add
	}
	if upd != nil {
		out["update"] = upd
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func tokens(s string) int { return (len([]rune(s)) + 3) / 4 }

func (f *Fake) record(user string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.lastUser = user
	return f.noUsage
}

func (f *Fake) openAIChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model    string        `json:"model"`
		Messages []chatMessage `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "invalid_request"}})
		return
	}
	if !f.check(w, r, false, req.Model) {
		return
	}
	var system, user, all strings.Builder
	last, images := "", 0
	for _, m := range req.Messages {
		all.WriteString(m.Content.Text)
		images += m.Content.ImageBytes
		if m.Role == "system" {
			system.WriteString(m.Content.Text)
		} else {
			user.WriteString(m.Content.Text)
			last = m.Content.Text
		}
	}
	text := answer(system.String(), user.String(), last)
	if images > 0 {
		text = imageAnswer(images)
	}
	out := map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": text}}}}
	if !f.record(user.String()) {
		out["usage"] = map[string]any{"prompt_tokens": tokens(all.String()), "completion_tokens": tokens(text)}
	}
	writeJSON(w, http.StatusOK, out)
}

func (f *Fake) anthropic(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model    string        `json:"model"`
		System   string        `json:"system"`
		Messages []chatMessage `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.Header.Get("anthropic-version") == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error"}})
		return
	}
	if !f.check(w, r, true, req.Model) {
		return
	}
	var user strings.Builder
	last, images := "", 0
	for _, m := range req.Messages {
		user.WriteString(m.Content.Text)
		images += m.Content.ImageBytes
		last = m.Content.Text
	}
	text := answer(req.System, user.String(), last)
	if images > 0 {
		text = imageAnswer(images)
	}
	out := map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
	if !f.record(user.String()) {
		out["usage"] = map[string]any{"input_tokens": tokens(req.System + user.String()), "output_tokens": tokens(text)}
	}
	writeJSON(w, http.StatusOK, out)
}

func (f *Fake) embeddings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model string          `json:"model"`
		Input json.RawMessage `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "invalid_request"}})
		return
	}
	var texts []string
	if json.Unmarshal(req.Input, &texts) != nil {
		var one string
		if json.Unmarshal(req.Input, &one) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "invalid_request"}})
			return
		}
		texts = []string{one}
	}
	if !f.check(w, r, false, req.Model) {
		return
	}
	f.record(strings.Join(texts, "\n"))
	data := make([]any, len(texts))
	n := 0
	for i, t := range texts {
		data[i] = map[string]any{"index": i, "embedding": Embedding(t)}
		n += tokens(t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "usage": map[string]any{"prompt_tokens": n}})
}

// MaxAudio is the largest audio the fake takes, as OpenAI does.
const MaxAudio = 25 << 20

func (f *Fake) transcribe(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxAudio+1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // the body is capped by MaxBytesReader above
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "invalid_request"}})
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "invalid_request"}})
		return
	}
	defer func() { _ = file.Close() }()
	if !f.check(w, r, false, r.FormValue("model")) {
		return
	}
	n, _ := io.Copy(io.Discard, io.LimitReader(file, MaxAudio+1))
	if n > MaxAudio {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": map[string]any{"code": "file_too_large"}})
		return
	}
	text := "Transcripción: " + strconv.FormatInt(n, 10) + " bytes"
	f.record(text)
	secs := math.Max(1, math.Floor(float64(n)/2000))
	writeJSON(w, http.StatusOK, map[string]any{"text": text, "language": "es", "duration": secs})
}

// Dimensions is the length of the fake's embeddings.
const Dimensions = 32

// synonyms are the words the fake treats as one, so a search by meaning can be tried: a
// question about «garantía» finds a text about «cobertura».
var synonyms = map[string]string{
	"cobertura": "garantia", "despacho": "envio", "envios": "envio", "entrega": "envio",
	"reembolso": "devolucion", "devoluciones": "devolucion", "devolver": "devolucion",
}

// Embedding is the fake's embedding of a text: its words (without accents, singular words and
// synonyms folded) hashed into Dimensions buckets, of length 1.
func Embedding(text string) []float64 {
	v := make([]float64, Dimensions)
	fold := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")
	for _, word := range strings.FieldsFunc(fold.Replace(strings.ToLower(text)), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) {
		if len(word) < 3 {
			continue
		}
		if s, ok := synonyms[word]; ok {
			word = s
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(word))
		v[h.Sum32()%Dimensions]++
	}
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	if norm == 0 {
		v[0], norm = 1, 1
	}
	norm = math.Sqrt(norm)
	for i := range v {
		v[i] /= norm
	}
	return v
}

func (f *Fake) models(w http.ResponseWriter, r *http.Request) {
	if !f.check(w, r, strings.HasPrefix(r.URL.Path, "/anthropic/"), "") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": []any{
		map[string]any{"id": "fake-chat"}, map[string]any{"id": "fake-embedding"},
	}})
}

func (f *Fake) setFail(w http.ResponseWriter, r *http.Request) {
	var fl Failure
	if err := json.NewDecoder(r.Body).Decode(&fl); err != nil || fl.Status == 0 {
		f.Fail(nil)
	} else {
		f.Fail(&fl)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (f *Fake) setDelay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Seconds float64 `json:"seconds"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	f.Delay(time.Duration(req.Seconds * float64(time.Second)))
	w.WriteHeader(http.StatusNoContent)
}

func (f *Fake) getCalls(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"calls": f.Calls()})
}

// toneAnswer is the tone of the customer's lines (spec 0058), by the words they use.
func toneAnswer(user string) string {
	// Like a person reading the thread, the newest line decides.
	lines := strings.Split(strings.TrimSpace(user), "\n")
	low := strings.ToLower(lines[len(lines)-1])
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	tone, reason := "neutral", "Pregunta sin apuro"
	switch {
	case has("molest", "enoj", "terrible", "angry"):
		tone, reason = "negative", "El cliente está molesto"
	case has("gracias", "thanks"):
		tone, reason = "positive", "El cliente agradece"
	}
	urgent := has("urgente", "urgent")
	b, _ := json.Marshal(map[string]any{"tone": tone, "urgent": urgent, "reason": reason})
	return string(b)
}
