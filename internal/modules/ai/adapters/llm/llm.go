// Package llm calls the AI providers of a company (spec 0040): one client for every provider
// that speaks the chat API of OpenAI, and one for Anthropic. It never logs a prompt, an
// answer or a key, and maps every failure to a domain.ProviderError reason.
package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/ai/app"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
)

// DefaultTimeout bounds one call (AI_TIMEOUT).
const DefaultTimeout = 30 * time.Second

// maxBody bounds what is read from a provider: a long answer is a few hundred KB at most.
const maxBody = 4 << 20

// anthropicVersion is the API version omni speaks with Anthropic.
const anthropicVersion = "2023-06-01"

// Options configure the client.
type Options struct {
	// AllowPrivate lets providers live in a private network (AI_ALLOW_PRIVATE_NETWORK: a local
	// Ollama, the fake provider of the tests).
	AllowPrivate bool
	// Timeout bounds one call; 0 is DefaultTimeout.
	Timeout time.Duration
}

// Client implements app.LLM.
type Client struct {
	http *http.Client
	opts Options
}

var _ app.LLM = (*Client)(nil)

// New returns the client.
func New(opts Options) *Client {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !opts.AllowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || isPrivate(ip) {
				return domain.ErrPrivateNetwork
			}
			return nil
		}
	}
	tr := &http.Transport{
		Proxy:                 nil, // a proxy would hide the dialed address
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: opts.Timeout,
		MaxIdleConns:          50,
		IdleConnTimeout:       90 * time.Second,
	}
	return &Client{opts: opts, http: &http.Client{
		Transport: tr,
		Timeout:   opts.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // an API never redirects; following one could leak the key
		},
	}}
}

func isPrivate(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// Chat asks the model for an answer to messages.
func (c *Client) Chat(ctx context.Context, t app.Target, msgs []domain.Message, maxTokens int) (app.Answer, error) {
	if t.Kind == domain.KindAnthropic {
		return c.anthropicChat(ctx, t, msgs, maxTokens)
	}
	type msg struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	body := struct {
		Model     string `json:"model"`
		Messages  []msg  `json:"messages"`
		MaxTokens int    `json:"max_tokens,omitempty"`
		Stream    bool   `json:"stream"`
	}{Model: t.Model, MaxTokens: maxTokens}
	for _, m := range msgs {
		body.Messages = append(body.Messages, msg{Role: m.Role, Content: m.Content})
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := c.do(ctx, t, http.MethodPost, "/chat/completions", body, &out); err != nil {
		return app.Answer{}, err
	}
	if len(out.Choices) == 0 {
		return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
	}
	a := app.Answer{Text: out.Choices[0].Message.Content}
	if out.Usage != nil && (out.Usage.PromptTokens > 0 || out.Usage.CompletionTokens > 0) {
		a.InputTokens, a.OutputTokens, a.Reported = out.Usage.PromptTokens, out.Usage.CompletionTokens, true
	}
	return a, nil
}

func (c *Client) anthropicChat(ctx context.Context, t app.Target, msgs []domain.Message, maxTokens int) (app.Answer, error) {
	type msg struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	body := struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
		System    string `json:"system,omitempty"`
		Messages  []msg  `json:"messages"`
	}{Model: t.Model, MaxTokens: maxTokens}
	for _, m := range msgs {
		if m.Role == "system" {
			body.System = strings.TrimSpace(body.System + "\n\n" + m.Content)
			continue
		}
		body.Messages = append(body.Messages, msg{Role: m.Role, Content: m.Content})
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage *struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := c.do(ctx, t, http.MethodPost, "/messages", body, &out); err != nil {
		return app.Answer{}, err
	}
	var text strings.Builder
	found := false
	for _, b := range out.Content {
		if b.Type == "text" {
			text.WriteString(b.Text)
			found = true
		}
	}
	if !found {
		return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
	}
	a := app.Answer{Text: text.String()}
	if out.Usage != nil && (out.Usage.InputTokens > 0 || out.Usage.OutputTokens > 0) {
		a.InputTokens, a.OutputTokens, a.Reported = out.Usage.InputTokens, out.Usage.OutputTokens, true
	}
	return a, nil
}

// imageAnswerToks bounds what a model writes about an image: a line and its text (2000 chars).
const imageAnswerToks = 800

// ReadImage asks a chat model with vision what an image shows (spec 0054): the image goes inline
// as base64, with domain.ImagePrompt as the instruction, in the format of the kind's API.
func (c *Client) ReadImage(ctx context.Context, t app.Target, f app.ImageFile) (app.Answer, error) {
	data := base64.StdEncoding.EncodeToString(f.Data)
	if t.Kind == domain.KindAnthropic {
		img := map[string]any{"type": "image", "source": map[string]string{"type": "base64", "media_type": f.ContentType, "data": data}}
		body := map[string]any{
			"model": t.Model, "max_tokens": imageAnswerToks, "system": domain.ImagePrompt,
			"messages": []map[string]any{{"role": "user", "content": []map[string]any{img, {"type": "text", "text": "Read this image."}}}},
		}
		var out struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			Usage *struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if err := c.send(ctx, t, http.MethodPost, "/messages", jsonBody(body), "application/json", c.transcribeTimeout(), &out); err != nil {
			return app.Answer{}, err
		}
		var text strings.Builder
		found := false
		for _, b := range out.Content {
			if b.Type == "text" {
				text.WriteString(b.Text)
				found = true
			}
		}
		if !found {
			return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
		}
		a := app.Answer{Text: text.String()}
		if out.Usage != nil && (out.Usage.InputTokens > 0 || out.Usage.OutputTokens > 0) {
			a.InputTokens, a.OutputTokens, a.Reported = out.Usage.InputTokens, out.Usage.OutputTokens, true
		}
		return a, nil
	}
	body := map[string]any{
		"model": t.Model, "max_tokens": imageAnswerToks, "stream": false,
		"messages": []map[string]any{
			{"role": "system", "content": domain.ImagePrompt},
			{"role": "user", "content": []map[string]any{
				{"type": "text", "text": "Read this image."},
				{"type": "image_url", "image_url": map[string]string{"url": "data:" + f.ContentType + ";base64," + data}},
			}},
		},
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := c.send(ctx, t, http.MethodPost, "/chat/completions", jsonBody(body), "application/json", c.transcribeTimeout(), &out); err != nil {
		return app.Answer{}, err
	}
	if len(out.Choices) == 0 {
		return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
	}
	a := app.Answer{Text: out.Choices[0].Message.Content}
	if out.Usage != nil && (out.Usage.PromptTokens > 0 || out.Usage.CompletionTokens > 0) {
		a.InputTokens, a.OutputTokens, a.Reported = out.Usage.PromptTokens, out.Usage.CompletionTokens, true
	}
	return a, nil
}

// jsonBody encodes v; a value of this package always encodes.
func jsonBody(v any) io.Reader {
	b, _ := json.Marshal(v)
	return bytes.NewReader(b)
}

// Embed makes the embeddings of the texts, in their order (spec 0041: the knowledge base keeps
// them).
func (c *Client) Embed(ctx context.Context, t app.Target, texts []string) (app.Answer, error) {
	if !t.Kind.Embeddings() {
		return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonModelNotFound}
	}
	body := struct {
		Model string   `json:"model"`
		Input []string `json:"input"`
	}{t.Model, texts}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage *struct {
			PromptTokens int `json:"prompt_tokens"`
		} `json:"usage"`
	}
	if err := c.do(ctx, t, http.MethodPost, "/embeddings", body, &out); err != nil {
		return app.Answer{}, err
	}
	if len(out.Data) != len(texts) {
		return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
	}
	vectors := make([][]float32, len(texts))
	for i, d := range out.Data {
		at := d.Index
		if at < 0 || at >= len(texts) || vectors[at] != nil {
			at = i // a provider that leaves the index out keeps the order
		}
		if len(d.Embedding) == 0 || (i > 0 && len(d.Embedding) != len(out.Data[0].Embedding)) {
			return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
		}
		vectors[at] = d.Embedding
	}
	for _, v := range vectors {
		if v == nil {
			return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
		}
	}
	a := app.Answer{Dimensions: len(vectors[0]), Vectors: vectors}
	if out.Usage != nil && out.Usage.PromptTokens > 0 {
		a.InputTokens, a.Reported = out.Usage.PromptTokens, true
	}
	return a, nil
}

// Models lists the models the provider offers to the key: the "Test" button.
func (c *Client) Models(ctx context.Context, t app.Target) ([]string, error) {
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		// Ollama's native list; its OpenAI side answers data too.
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := c.do(ctx, t, http.MethodGet, "/models", nil, &out); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out.Data)+len(out.Models))
	for _, d := range out.Data {
		ids = append(ids, d.ID)
	}
	for _, m := range out.Models {
		ids = append(ids, m.Name)
	}
	return ids, nil
}

func (c *Client) do(ctx context.Context, t app.Target, method, path string, in, out any) error {
	var body io.Reader
	contentType := ""
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("ai: encode request: %w", err)
		}
		body, contentType = bytes.NewReader(b), "application/json"
	}
	return c.send(ctx, t, method, path, body, contentType, c.opts.Timeout, out)
}

// send makes one request to the provider and decodes its JSON answer into out.
func (c *Client) send(ctx context.Context, t app.Target, method, path string, body io.Reader, contentType string, timeout time.Duration, out any) error {
	base := t.Kind.BaseURL(t.BaseURL)
	u, err := url.Parse(base + path)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return &domain.ProviderError{Reason: domain.ReasonUnavailable}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return &domain.ProviderError{Reason: domain.ReasonUnavailable}
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("User-Agent", "omni")
	if t.Kind == domain.KindAnthropic {
		req.Header.Set("anthropic-version", anthropicVersion)
		if t.Key != "" {
			req.Header.Set("x-api-key", t.Key)
		}
	} else if t.Key != "" {
		req.Header.Set("Authorization", "Bearer "+t.Key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return transportError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return transportError(ctx, err)
	}
	if resp.StatusCode >= 300 {
		return &domain.ProviderError{Reason: statusReason(resp.StatusCode, data)}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return &domain.ProviderError{Reason: domain.ReasonBadResponse}
	}
	return nil
}

// transcribeTimeout bounds a transcription: the upload of the audio and its decoding take
// longer than a chat answer.
func (c *Client) transcribeTimeout() time.Duration { return 4 * c.opts.Timeout }

// Transcribe sends an audio to /audio/transcriptions, as OpenAI and those like it take it.
// The seconds come from the provider when it says them (duration or usage.seconds).
func (c *Client) Transcribe(ctx context.Context, t app.Target, f app.AudioFile) (app.Answer, error) {
	if !t.Kind.Audio() {
		return app.Answer{}, &domain.ProviderError{Reason: domain.ReasonModelNotFound}
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("model", t.Model)
	_ = w.WriteField("response_format", "json")
	if f.Language != "" {
		_ = w.WriteField("language", f.Language)
	}
	h := make(textproto.MIMEHeader)
	name := f.Filename
	if name == "" {
		name = "audio"
	}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))
	h.Set("Content-Type", f.ContentType)
	part, err := w.CreatePart(h)
	if err != nil {
		return app.Answer{}, fmt.Errorf("ai: encode audio: %w", err)
	}
	if _, err := io.Copy(part, io.LimitReader(f.Body, domain.MaxAudioBytes+1)); err != nil {
		return app.Answer{}, fmt.Errorf("ai: read audio: %w", err)
	}
	if err := w.Close(); err != nil {
		return app.Answer{}, fmt.Errorf("ai: encode audio: %w", err)
	}
	var out struct {
		Text     string   `json:"text"`
		Language string   `json:"language"`
		Duration *float64 `json:"duration"`
		Usage    *struct {
			Type    string   `json:"type"`
			Seconds *float64 `json:"seconds"`
		} `json:"usage"`
	}
	if err := c.send(ctx, t, http.MethodPost, "/audio/transcriptions", &buf, w.FormDataContentType(), c.transcribeTimeout(), &out); err != nil {
		return app.Answer{}, err
	}
	a := app.Answer{Text: out.Text, Language: out.Language}
	switch {
	case out.Duration != nil && *out.Duration > 0:
		a.AudioSeconds, a.Reported = int(math.Ceil(*out.Duration)), true
	case out.Usage != nil && out.Usage.Seconds != nil && *out.Usage.Seconds > 0:
		a.AudioSeconds, a.Reported = int(math.Ceil(*out.Usage.Seconds)), true
	}
	return a, nil
}

func transportError(ctx context.Context, err error) error {
	var ne net.Error
	switch {
	case errors.Is(err, domain.ErrPrivateNetwork):
		return &domain.ProviderError{Reason: domain.ReasonPrivateNetwork}
	case errors.Is(err, context.Canceled) && ctx.Err() == context.Canceled:
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return &domain.ProviderError{Reason: domain.ReasonTimeout}
	}
	return &domain.ProviderError{Reason: domain.ReasonUnavailable}
}

// statusReason reads why a provider refused: the status first, then the error code that
// OpenAI-style providers put in the body (a 429 can be a quota, a 400 a missing model).
func statusReason(status int, body []byte) string {
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	code := ""
	if json.Unmarshal(body, &e) == nil && len(e.Error) > 0 {
		var obj struct {
			Code any    `json:"code"`
			Type string `json:"type"`
		}
		if json.Unmarshal(e.Error, &obj) == nil {
			code = strings.ToLower(fmt.Sprint(obj.Code) + " " + obj.Type)
		}
	}
	switch {
	case strings.Contains(code, "insufficient_quota"), strings.Contains(code, "billing"), status == http.StatusPaymentRequired:
		return domain.ReasonQuota
	case strings.Contains(code, "model_not_found"), strings.Contains(code, "not_found_error"), status == http.StatusNotFound:
		return domain.ReasonModelNotFound
	case status == http.StatusUnauthorized, status == http.StatusForbidden, strings.Contains(code, "invalid_api_key"), strings.Contains(code, "authentication"):
		return domain.ReasonInvalidKey
	case status == http.StatusTooManyRequests:
		return domain.ReasonRateLimited
	case status == http.StatusRequestTimeout, status == http.StatusGatewayTimeout:
		return domain.ReasonTimeout
	case status >= 500:
		return domain.ReasonUnavailable
	}
	return domain.ReasonBadResponse
}
