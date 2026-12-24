package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCostE8(t *testing.T) {
	// 0.40 USD in and 1.60 USD out per million tokens; 1000 and 500 tokens cost 0.0012 USD.
	assert.Equal(t, int64(120_000), CostE8(1000, 500, 400_000, 1_600_000))
	assert.Equal(t, int64(0), CostE8(1000, 500, 0, 0), "a model without a price counts nothing")
	// A single token at 0.10 per million is 1e-7 USD: 10 units of 1e-8.
	assert.Equal(t, int64(10), CostE8(1, 0, 100_000, 0))
}

func TestEstimateTokens(t *testing.T) {
	assert.Equal(t, 0, EstimateTokens(""))
	assert.Equal(t, 1, EstimateTokens("a"))
	assert.Equal(t, 2, EstimateTokens("ñandú ok"), "by characters, not bytes")
	assert.Equal(t, 25, EstimateTokens(strings.Repeat("x", 100)))
}

func TestMonthAndDayInTheCompanyZone(t *testing.T) {
	ba, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	require.NoError(t, err)
	// 1 Feb 01:30 UTC is still 31 Jan in Buenos Aires.
	at := time.Date(2027, 2, 1, 1, 30, 0, 0, time.UTC)
	month, start := Month(at, ba)
	assert.Equal(t, "2027-01", month)
	assert.Equal(t, time.Date(2027, 1, 1, 0, 0, 0, 0, ba), start)
	assert.Equal(t, time.Date(2027, 1, 31, 0, 0, 0, 0, ba), DayStart(at, ba))
	month, _ = Month(at, nil)
	assert.Equal(t, "2027-02", month)
}

func TestRenderKeepsTheNewestWithinLimits(t *testing.T) {
	var lines []Line
	for i := 0; i < 60; i++ {
		lines = append(lines, Line{Author: "customer", Text: "m" + strings.Repeat("x", 10)})
	}
	lines = append(lines, Line{Author: "note", Text: "secret note"}, Line{Author: "agent", Text: "last"})
	out := Render(Transcript{Channel: "whatsapp", FirstName: "Ana", Lines: lines}, false)
	assert.True(t, strings.HasPrefix(out, "Channel: whatsapp\n"))
	assert.NotContains(t, out, "secret note", "notes only go in the summary")
	assert.Equal(t, MaxContextMessages+1, strings.Count(out, "\n")+1, "the header and 40 lines")
	assert.True(t, strings.HasSuffix(out, "Agent: last"))
	assert.Contains(t, out, "Customer (Ana): ")

	withNotes := Render(Transcript{Lines: lines}, true)
	assert.Contains(t, withNotes, "Internal note: secret note")

	long := Render(Transcript{Lines: []Line{
		{Author: "customer", Text: strings.Repeat("a", 9000)},
		{Author: "customer", Text: strings.Repeat("b", 9000)},
	}}, false)
	assert.LessOrEqual(t, len([]rune(long)), MaxContextChars)
	assert.NotContains(t, long, "a", "the oldest goes first")

	huge := Render(Transcript{Lines: []Line{{Author: "agent", Text: strings.Repeat("z", 20000)}}}, false)
	assert.Equal(t, MaxContextChars, len([]rune(huge)))
}

func TestParseClassification(t *testing.T) {
	tags := []string{"Billing", "shipping", "refund", "vip"}
	c := ParseClassification("```json\n{\"tags\":[\"billing\",\"nope\",\"Billing\",\"refund\",\"vip\",\"shipping\"],\"priority\":\"HIGH\"}\n```", tags)
	assert.Equal(t, []string{"Billing", "refund", "vip"}, c.Tags, "existing tags only, by the company's spelling, at most 3")
	assert.Equal(t, "high", c.Priority)

	assert.Equal(t, Classification{}, ParseClassification("not json", tags))
	assert.Equal(t, Classification{}, ParseClassification(`{"tags": 5, "priority": "soon"}`, tags))
	c = ParseClassification(`Sure! {"tags":[1,"shipping"],"priority":"low"} hope it helps`, tags)
	assert.Equal(t, []string{"shipping"}, c.Tags)
	assert.Equal(t, "low", c.Priority)
}

func TestCleanAnswer(t *testing.T) {
	assert.Equal(t, "Hola", CleanAnswer("  \"Hola\"  "))
	assert.Equal(t, "line 1\nline 2", CleanAnswer("```\nline 1\nline 2\n```"))
	assert.Equal(t, "say \"hi\" now", CleanAnswer("say \"hi\" now"))
}

func TestValidateProvider(t *testing.T) {
	key := "sk-abc"
	assert.NoError(t, ValidateProvider(KindOpenAI, "OpenAI", "", &key, false))
	assert.NoError(t, ValidateProvider(KindOllama, "Local", "", nil, false), "ollama needs no key")
	assert.NoError(t, ValidateProvider(KindDeepSeek, "DS", "", nil, true), "the stored key is kept")

	var ve *ValidationError
	err := ValidateProvider(KindOpenAICompatible, "", "ftp://x", nil, false)
	require.ErrorAs(t, err, &ve)
	assert.ElementsMatch(t, []FieldError{{"name", "invalid"}, {"base_url", "invalid"}, {"api_key", "required"}}, ve.Fields)

	err = ValidateProvider(KindOpenAICompatible, "Mine", "", &key, false)
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, []FieldError{{"base_url", "required"}}, ve.Fields)

	bad := "sk abc"
	assert.Error(t, ValidateProvider(KindOpenAI, "x", "https://user:pw@host/v1", &bad, false))
	assert.Error(t, ValidateProvider(Kind("cohere"), "x", "", &key, false))
}

func TestKinds(t *testing.T) {
	assert.Equal(t, "https://api.deepseek.com/v1", KindDeepSeek.BaseURL(""))
	assert.Equal(t, "http://h:1/v1", KindOpenAI.BaseURL(" http://h:1/v1/ "))
	assert.False(t, KindDeepSeek.Embeddings())
	assert.True(t, KindOllama.Embeddings())
	assert.Equal(t, "", Last4("abc"))
	assert.Equal(t, "wxyz", Last4("sk-1234wxyz"))
	for _, k := range PromptKeys {
		assert.NotEmpty(t, DefaultPrompts[k], k)
	}
}
