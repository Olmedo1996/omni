// Package domain holds the rules of the AI foundation (spec 0040): providers, models with their
// prices, the features that use them, what a call costs and what may be sent to a provider.
package domain

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// KeyPurpose binds a sealed API key to its use (the AAD of credcrypt, ADR-0040).
const KeyPurpose = "ai.provider_key"

// Kind is the kind of an AI provider. Every kind but Anthropic speaks the chat API of OpenAI.
type Kind string

// Kinds of provider.
const (
	KindOpenAI           Kind = "openai"
	KindDeepSeek         Kind = "deepseek"
	KindAnthropic        Kind = "anthropic"
	KindGemini           Kind = "gemini"
	KindGroq             Kind = "groq"
	KindMistral          Kind = "mistral"
	KindOpenRouter       Kind = "openrouter"
	KindOllama           Kind = "ollama"
	KindOpenAICompatible Kind = "openai_compatible"
)

// Kinds lists the provider kinds in the order the settings show them.
var Kinds = []Kind{KindOpenAI, KindDeepSeek, KindAnthropic, KindGemini, KindGroq, KindMistral, KindOpenRouter, KindOllama, KindOpenAICompatible}

// defaultBase is where each known kind answers; Ollama and the compatible kind take their own.
var defaultBase = map[Kind]string{
	KindOpenAI:     "https://api.openai.com/v1",
	KindDeepSeek:   "https://api.deepseek.com/v1",
	KindAnthropic:  "https://api.anthropic.com/v1",
	KindGemini:     "https://generativelanguage.googleapis.com/v1beta/openai",
	KindGroq:       "https://api.groq.com/openai/v1",
	KindMistral:    "https://api.mistral.ai/v1",
	KindOpenRouter: "https://openrouter.ai/api/v1",
	KindOllama:     "http://localhost:11434/v1",
}

// Valid reports whether k is a known kind.
func (k Kind) Valid() bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

// NeedsKey reports whether the kind needs an API key: only a local Ollama works without one.
func (k Kind) NeedsKey() bool { return k != KindOllama }

// NeedsURL reports whether the admin must give the address: the compatible kind has none of its own.
func (k Kind) NeedsURL() bool { return k == KindOpenAICompatible }

// Embeddings reports whether the kind can make embeddings.
func (k Kind) Embeddings() bool {
	switch k {
	case KindOpenAI, KindGemini, KindMistral, KindOllama, KindOpenAICompatible:
		return true
	}
	return false
}

// Audio reports whether the kind transcribes audio: the ones that speak OpenAI's
// /audio/transcriptions (spec 0054).
func (k Kind) Audio() bool {
	switch k {
	case KindOpenAI, KindGroq, KindMistral, KindOpenAICompatible:
		return true
	}
	return false
}

// Vision says the kind's chat API takes images (spec 0054): all but DeepSeek's.
func (k Kind) Vision() bool { return k != KindDeepSeek }

// BaseURL returns the address to call: the one given, or the kind's own.
func (k Kind) BaseURL(given string) string {
	if g := strings.TrimRight(strings.TrimSpace(given), "/"); g != "" {
		return g
	}
	return defaultBase[k]
}

// Feature is what the AI is used for. Each feature uses at most one model.
type Feature string

// Features of the AI.
const (
	FeatureRewrite   Feature = "rewrite"
	FeatureSummary   Feature = "summary"
	FeatureReply     Feature = "reply"
	FeatureClassify  Feature = "classify"
	FeatureEmbedding Feature = "embedding"
	// FeatureCopilot is the copilot of a conversation and the FAQ made from one (spec 0041).
	// Without its own model it uses the model of suggested replies.
	FeatureCopilot Feature = "copilot"
	// FeatureAssistant is the assistant that answers customers (spec 0048). Its model is set
	// with the assistant; without one it uses the model of suggested replies.
	FeatureAssistant Feature = "assistant"
	// FeatureTranscription turns audios into text (spec 0054); its model is an audio one.
	FeatureTranscription Feature = "transcription"
	// FeatureVision reads images (spec 0054); its model is a chat model that takes images.
	FeatureVision Feature = "vision"
	// FeatureTone reads the customer's tone (spec 0058). Without its own model it uses the
	// classification model, then the model of suggested replies.
	FeatureTone Feature = "tone"
	// FeatureMemory saves what the AI remembers of a contact when a conversation is resolved
	// (spec 0064). It uses the assistant's model, then the model of suggested replies.
	FeatureMemory Feature = "memory"
	// FeatureTest is the "Test" button of a provider; it is recorded but has no model setting.
	FeatureTest Feature = "test"
)

// Features are the features with a model setting, in the order the settings show them.
var Features = []Feature{FeatureRewrite, FeatureSummary, FeatureReply, FeatureCopilot, FeatureClassify, FeatureTone, FeatureEmbedding, FeatureTranscription, FeatureVision}

// Purpose is what a model is for: chat (text), embeddings or audio transcription.
type Purpose string

// Purposes of a model.
const (
	PurposeChat      Purpose = "chat"
	PurposeEmbedding Purpose = "embedding"
	PurposeAudio     Purpose = "audio"
)

// Purpose returns what kind of model a feature needs.
func (f Feature) Purpose() Purpose {
	switch f {
	case FeatureEmbedding:
		return PurposeEmbedding
	case FeatureTranscription:
		return PurposeAudio
	}
	return PurposeChat
}

// Provider is where a company's AI runs. The key itself never leaves the server.
type Provider struct {
	ID          uuid.UUID
	Kind        Kind
	Name        string
	BaseURL     string
	HasKey      bool
	KeyLast4    string
	LastError   string
	LastErrorAt *time.Time
	LastOKAt    *time.Time
	Version     int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Model is one model of a provider, with its price in USD per million tokens (or, for an audio
// model, per minute), in millionths of a dollar (6 decimals, like the column).
type Model struct {
	ID                uuid.UUID
	ProviderID        uuid.UUID
	Model             string
	Purpose           Purpose
	InputPriceMicros  int64
	OutputPriceMicros int64
	// MinutePriceMicros is the price of a minute of audio (an audio model).
	MinutePriceMicros int64
	// Vision says a chat model also takes images (spec 0054).
	Vision  bool
	Version int32
}

// DefaultDailyCalls is the daily cap per person of a company that never changed it.
const DefaultDailyCalls = 200

// Settings are the AI choices of a company.
type Settings struct {
	Enabled bool
	// Models by feature; a missing feature has no model.
	Models map[Feature]uuid.UUID
	// BudgetCents is the monthly budget in USD cents; nil has no budget.
	BudgetCents       *int64
	DailyCallsPerUser int32
	// AutoTranscribe transcribes by itself every audio a customer sends (spec 0054).
	AutoTranscribe bool
	// AutoReadImages reads by itself every image a customer sends (spec 0054).
	AutoReadImages bool
	// AutoTone reads the tone of what the customer writes (spec 0058); ToneRaisesPriority
	// lets that tone raise the priority of the conversation.
	AutoTone           bool
	ToneRaisesPriority bool
	Version            int32
}

// Limits of what is sent to a provider (spec 0040 §5).
const (
	MaxContextMessages = 40
	MaxContextChars    = 12000
	MaxDraftChars      = 8000
	MaxTags            = 3
	MaxPromptChars     = 8000
)

// Errors of the use cases.
var (
	ErrNotFound = errors.New("ai: not found")
	// ErrJobTenantMismatch: a job's company is not the one of its context.
	ErrJobTenantMismatch = errors.New("ai: job company mismatch")
	ErrNameTaken         = errors.New("ai: name taken")
	ErrActionNameTaken   = errors.New("ai: external action name taken")
	ErrModelTaken        = errors.New("ai: model already added")
	ErrVersion           = errors.New("ai: version mismatch")
	ErrNotConfigured     = errors.New("ai: feature has no model")
	ErrDisabled          = errors.New("ai: disabled")
	ErrBudgetReached     = errors.New("ai: monthly budget reached")
	ErrDailyLimit        = errors.New("ai: daily limit reached")
	ErrPrivateNetwork    = errors.New("ai: provider address is on a private network")
	ErrModelPurpose      = errors.New("ai: model is not for this feature")
)

// ProviderError is a failure of a call to the provider, by a code the interface explains.
type ProviderError struct{ Reason string }

func (e *ProviderError) Error() string { return "ai: provider: " + e.Reason }

// Reasons of a ProviderError.
const (
	ReasonInvalidKey    = "invalid_key"
	ReasonQuota         = "quota"
	ReasonModelNotFound = "model_not_found"
	ReasonRateLimited   = "rate_limited"
	ReasonTimeout       = "timeout"
	ReasonBadResponse   = "bad_response"
	ReasonUnavailable   = "unavailable"
	// ReasonPrivateNetwork: the address resolves to a private network and
	// AI_ALLOW_PRIVATE_NETWORK is off.
	ReasonPrivateNetwork = "private_network"
)

// FieldError is one invalid field of a request.
type FieldError struct{ Field, Code string }

// ValidationError lists the invalid fields of a request.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "ai: invalid request" }

// ValidateProvider checks a provider before it is saved.
func ValidateProvider(kind Kind, name, baseURL string, key *string, hasKey bool) error {
	var fields []FieldError
	if !kind.Valid() {
		fields = append(fields, FieldError{"kind", "invalid"})
	}
	if n := strings.TrimSpace(name); n == "" || len([]rune(n)) > 60 {
		fields = append(fields, FieldError{"name", "invalid"})
	}
	u := strings.TrimSpace(baseURL)
	switch {
	case u == "" && kind.NeedsURL():
		fields = append(fields, FieldError{"base_url", "required"})
	case u != "":
		p, err := url.Parse(u)
		if err != nil || (p.Scheme != "https" && p.Scheme != "http") || p.Host == "" || len(u) > 300 || p.User != nil {
			fields = append(fields, FieldError{"base_url", "invalid"})
		}
	}
	if key != nil && (len(*key) > 500 || strings.ContainsAny(*key, " \n\r\t")) {
		fields = append(fields, FieldError{"api_key", "invalid"})
	}
	if kind.Valid() && kind.NeedsKey() && !hasKey && (key == nil || *key == "") {
		fields = append(fields, FieldError{"api_key", "required"})
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// Last4 is what the settings show of a key.
func Last4(key string) string {
	r := []rune(key)
	if len(r) <= 4 {
		return ""
	}
	return string(r[len(r)-4:])
}

// CostE8 is what a call costs, in hundred-millionths of a dollar (the 8 decimals of the
// column): each token of input and output at the model's price per million.
func CostE8(inputTokens, outputTokens int, inputMicros, outputMicros int64) int64 {
	// micros per million tokens = 1e-12 USD per token = 1e-4 of a 1e-8 unit.
	total := int64(inputTokens)*inputMicros + int64(outputTokens)*outputMicros
	return (total + 5000) / 10000
}

// AudioCostE8 is what a transcription costs: its seconds at the model's price per minute, in
// hundred-millionths of a dollar.
func AudioCostE8(seconds int, minuteMicros int64) int64 {
	// micros per minute = 100 e8 per minute; per second, a sixtieth of it.
	return (int64(seconds)*minuteMicros*100 + 30) / 60
}

// EstimateTokens guesses the tokens of a text when the provider does not say: a quarter of
// its characters, at least one for any text.
func EstimateTokens(s string) int {
	n := len([]rune(s))
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}

// Month is the calendar month of t where the company is, as YYYY-MM, and when it started.
func Month(t time.Time, loc *time.Location) (string, time.Time) {
	if loc == nil {
		loc = time.UTC
	}
	l := t.In(loc)
	start := time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, loc)
	return start.Format("2006-01"), start
}

// DayStart is when the day of t started where the company is.
func DayStart(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, loc)
}
