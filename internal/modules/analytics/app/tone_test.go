package app

import "testing"

func TestSummarizeTone(t *testing.T) {
	rep := summarizeTone([]ToneRow{
		{Tone: "negative", Conversations: 3, Resolved: 1, Replied: 2, ReplySeconds: 60},
		{Tone: "negative", Urgent: true, Conversations: 1, Replied: 1, ReplySeconds: 30},
		{Tone: "neutral", Urgent: true, Conversations: 1, Replied: 1, ReplySeconds: 90},
		{Tone: "none", Conversations: 4},
	})
	if rep.Conversations != 9 {
		t.Fatalf("total %d", rep.Conversations)
	}
	want := []string{"urgent", "negative", "neutral", "positive", "unread"}
	for i, g := range rep.Groups {
		if g.Tone != want[i] {
			t.Fatalf("group %d is %s", i, g.Tone)
		}
	}
	urgent, negative, positive, unread := rep.Groups[0], rep.Groups[1], rep.Groups[3], rep.Groups[4]
	if urgent.Conversations != 2 || urgent.ReplySeconds == nil || *urgent.ReplySeconds != 60 {
		t.Errorf("urgent: %+v", urgent)
	}
	if negative.Conversations != 3 || negative.Resolved != 1 || *negative.ReplySeconds != 60 {
		t.Errorf("negative: %+v", negative)
	}
	if positive.Conversations != 0 || positive.ReplySeconds != nil {
		t.Errorf("positive: %+v", positive)
	}
	if unread.Conversations != 4 || unread.ReplySeconds != nil {
		t.Errorf("unread: %+v", unread)
	}
}
