package app

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSummarizeAssistant(t *testing.T) {
	got := summarizeAssistant([]AssistantOutcome{
		{End: "assistant_handoff", Reason: "asked_human", Count: 2},
		{End: "assistant_handoff", Reason: "no_answer", Count: 3},
		{End: "assistant_handoff", Reason: "reply_limit", Count: 2},
		{End: "assistant_stopped", Reason: "agent_replied", Count: 1},
		{End: "assistant_stopped", Reason: "stopped", Count: 1},
		{End: "", Reason: "", Count: 4},
	})
	require.Equal(t, int64(13), got.Attended)
	require.Equal(t, int64(7), got.HandedOff)
	require.Equal(t, int64(2), got.TakenOver)
	require.Equal(t, int64(4), got.WithoutHandoff)
	require.Equal(t, []ReasonCount{{"no_answer", 3}, {"asked_human", 2}, {"reply_limit", 2}}, got.Reasons)

	empty := summarizeAssistant(nil)
	require.Zero(t, empty.Attended)
	require.NotNil(t, empty.Reasons)
}
