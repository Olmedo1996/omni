package domain

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSettingsNormalize(t *testing.T) {
	inbox := uuid.New()
	s, err := Settings{InboxID: inbox, Enabled: true, Message: "  Gracias  ", TagRule: TagsAny, Tags: []string{" VIP ", "vip", "soporte"}}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if s.Message != "Gracias" || s.WindowDays != DefaultWindow || len(s.Tags) != 2 || s.Tags[0] != "vip" {
		t.Fatalf("normalized: %+v", s)
	}
	s, err = Settings{InboxID: inbox, TagRule: TagsIgnored, Tags: []string{"x"}}.Normalize()
	if err != nil || len(s.Tags) != 0 {
		t.Fatalf("tags of none: %+v %v", s, err)
	}
	for name, in := range map[string]Settings{
		"window":     {WindowDays: 91},
		"rule":       {TagRule: "some"},
		"no tags":    {TagRule: TagsNoneOf},
		"long text":  {Message: string(bytes.Repeat([]byte("a"), MaxMessage+1))},
		"control":    {Message: "a\x00b"},
		"many tags":  {TagRule: TagsAny, Tags: manyTags(MaxTags + 1)},
		"window low": {WindowDays: -1},
	} {
		var ve *ValidationError
		if _, err := in.Normalize(); !errors.As(err, &ve) {
			t.Errorf("%s: want a validation error, got %v", name, err)
		}
	}
}

func manyTags(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "t" + uuid.NewString()[:8]
	}
	return out
}

func TestDecide(t *testing.T) {
	now := time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	started, replied := now.Add(-time.Hour), now.Add(-50*time.Minute)
	on := Settings{Enabled: true, TagRule: TagsIgnored}
	base := Resolution{Resolved: true, CycleStartedAt: &started, CycleRepliedAt: &replied, Tags: []string{"VIP"}}
	recent, old := now.Add(-2*time.Hour), now.Add(-25*time.Hour)
	cases := []struct {
		name string
		s    Settings
		r    func(Resolution) Resolution
		want string
	}{
		{"sends", on, func(r Resolution) Resolution { return r }, ""},
		{"off", Settings{}, func(r Resolution) Resolution { return r }, SkipOff},
		{"reopened", on, func(r Resolution) Resolution { r.Resolved = false; return r }, SkipReopened},
		{"no cycle", on, func(r Resolution) Resolution { r.CycleStartedAt = nil; return r }, SkipNoCycle},
		{"nobody answered", on, func(r Resolution) Resolution { r.CycleRepliedAt = nil; return r }, SkipNoReply},
		{"a survey 2 h ago", on, func(r Resolution) Resolution { r.LastSurveyAt = &recent; return r }, SkipRecent},
		{"a survey 25 h ago", on, func(r Resolution) Resolution { r.LastSurveyAt = &old; return r }, ""},
		{"any tag matches", Settings{Enabled: true, TagRule: TagsAny, Tags: []string{"vip"}}, func(r Resolution) Resolution { return r }, ""},
		{"any tag misses", Settings{Enabled: true, TagRule: TagsAny, Tags: []string{"ventas"}}, func(r Resolution) Resolution { return r }, SkipTags},
		{"none of matches", Settings{Enabled: true, TagRule: TagsNoneOf, Tags: []string{"vip"}}, func(r Resolution) Resolution { return r }, SkipTags},
		{"none of misses", Settings{Enabled: true, TagRule: TagsNoneOf, Tags: []string{"spam"}}, func(r Resolution) Resolution { return r }, ""},
	}
	for _, c := range cases {
		send, why := Decide(c.s, c.r(base), now)
		if why != c.want || send != (c.want == "") {
			t.Errorf("%s: got %v %q, want %q", c.name, send, why, c.want)
		}
	}
}

func TestToken(t *testing.T) {
	tenant := uuid.New()
	raw, tok, err := NewToken(bytes.NewReader(bytes.Repeat([]byte{7}, 64)), tenant)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseToken(raw)
	if err != nil || got.Tenant != tenant || !bytes.Equal(got.Hash, tok.Hash) {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	for _, bad := range []string{"", "short", raw[:63] + "!", string(bytes.Repeat([]byte("A"), 64))} {
		if _, err := ParseToken(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestAnswerNormalize(t *testing.T) {
	a, err := Answer{Rating: 4, Comment: "  bien  "}.Normalize()
	if err != nil || a.Comment != "bien" {
		t.Fatalf("%+v %v", a, err)
	}
	for _, bad := range []Answer{{Rating: 0}, {Rating: 6}, {Rating: 3, Comment: string(bytes.Repeat([]byte("x"), MaxComment+1))}} {
		if _, err := bad.Normalize(); err == nil {
			t.Errorf("%+v: want an error", bad)
		}
	}
}

func TestFigures(t *testing.T) {
	var f Figures
	if f.Score() != nil || f.ResponseRate() != nil {
		t.Fatal("no data must be nil")
	}
	f = Figures{Sent: 10, Responses: 4, Satisfied: 3}
	if *f.Score() != 75 || *f.ResponseRate() != 40 {
		t.Fatalf("score %v rate %v", *f.Score(), *f.ResponseRate())
	}
	if DefaultMessage("en-US") == DefaultMessage("es") {
		t.Fatal("default messages by language")
	}
}
