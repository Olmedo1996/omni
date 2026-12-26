package domain

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestAudioCostE8(t *testing.T) {
	// 0.006 USD a minute: a minute costs 0.006, a second a sixtieth of it, rounded.
	assert.Equal(t, int64(600_000), AudioCostE8(60, 6000))
	assert.Equal(t, int64(10_000), AudioCostE8(1, 6000))
	assert.Equal(t, int64(0), AudioCostE8(90, 0), "a model without a price counts nothing")
	assert.Equal(t, int64(0), AudioCostE8(0, 6000))
}

func TestEstimateAudioSeconds(t *testing.T) {
	assert.Equal(t, 1, EstimateAudioSeconds(0), "any audio is at least a second")
	assert.Equal(t, 1, EstimateAudioSeconds(1999))
	assert.Equal(t, 30, EstimateAudioSeconds(60_000))
}

func TestTrimTranscript(t *testing.T) {
	assert.Equal(t, "hola", TrimTranscript("  hola \n"))
	assert.Equal(t, "", TrimTranscript("   "), "silence is empty: the reading says no_speech")

	long := strings.Repeat("palabra ", MaxTranscriptChars)
	got := TrimTranscript(long)
	assert.LessOrEqual(t, utf8.RuneCountInString(got), MaxTranscriptChars+1)
	assert.True(t, strings.HasSuffix(got, "palabra…"), "it is cut at a word, with an ellipsis")

	ñ := strings.Repeat("ñ", MaxTranscriptChars+10)
	assert.Equal(t, MaxTranscriptChars+1, utf8.RuneCountInString(TrimTranscript(ñ)), "it counts characters, not bytes")
	assert.True(t, utf8.ValidString(TrimTranscript("ok \xff")))
}

func TestReadingReason(t *testing.T) {
	assert.Equal(t, "", ReadingReason(nil))
	assert.Equal(t, ReadingDisabled, ReadingReason(ErrDisabled))
	assert.Equal(t, ReadingNotConfigured, ReadingReason(fmt.Errorf("prepare: %w", ErrNotConfigured)))
	assert.Equal(t, ReadingBudget, ReadingReason(ErrBudgetReached))
	assert.Equal(t, "", ReadingReason(ErrDailyLimit), "the daily cap is decided by the job")
}

func TestTranscriptionNeedsAnAudioModel(t *testing.T) {
	assert.Equal(t, PurposeAudio, FeatureTranscription.Purpose())
	assert.True(t, KindOpenAI.Audio())
	assert.True(t, KindGroq.Audio())
	assert.False(t, KindAnthropic.Audio(), "Anthropic has no transcription endpoint")
	assert.False(t, KindDeepSeek.Audio())
}
