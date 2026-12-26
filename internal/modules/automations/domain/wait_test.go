package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestWaitVerdict(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	thirty := 30
	rule := Rule{Active: true, Event: EventNoCustomerReply, WaitMinutes: &thirty}
	w := Wait{ID: uuid.New(), Kind: EventNoCustomerReply, EpisodeSeq: 7, DueAt: now.Add(-time.Minute)}
	open := Episodes{NoCustomerReply: 7}

	off := rule
	off.Active = false
	other := rule
	other.Event = EventNoTeamReply
	statusRule := rule
	statusRule.Conditions = Group{Match: MatchAll, Conditions: []Condition{{Field: FieldStatus, Op: OpIn, Values: []string{"resolved"}}}}
	late := w
	late.DueAt = now.Add(-WaitLateLimit - time.Minute)

	for name, c := range map[string]struct {
		w    Wait
		r    Rule
		e    Episodes
		want string
	}{
		"acts":                   {w, rule, open, ""},
		"rule off":               {w, off, open, WaitRuleChanged},
		"rule on another event":  {w, other, open, WaitRuleChanged},
		"too late":               {late, rule, open, WaitExpired},
		"customer answered":      {w, rule, Episodes{}, WaitEpisodeMoved},
		"a new episode":          {w, rule, Episodes{NoCustomerReply: 9}, WaitEpisodeMoved},
		"resolved":               {w, rule, Episodes{NoCustomerReply: 7, Resolved: true}, WaitResolved},
		"resolved, rule asks it": {w, statusRule, Episodes{NoCustomerReply: 7, Resolved: true}, ""},
	} {
		if got := WaitVerdict(c.w, c.r, c.e, now); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestWaitFields(t *testing.T) {
	acts := []Action{{Type: ActionAddTags, Tags: []string{"x"}}}
	ten, five, big := 10, 5, MaxWaitMinutes+1
	for name, c := range map[string]struct {
		f  Fields
		ok bool
	}{
		"wait required":       {Fields{Name: "x", Event: EventNoTeamReply, Actions: acts}, false},
		"wait too short":      {Fields{Name: "x", Event: EventNoTeamReply, WaitMinutes: &five, Actions: acts}, false},
		"wait too long":       {Fields{Name: "x", Event: EventNoCustomerReply, WaitMinutes: &big, Actions: acts}, false},
		"wait on other event": {Fields{Name: "x", Event: EventMessageReceived, WaitMinutes: &ten, Actions: acts}, false},
		"ok":                  {Fields{Name: "x", Event: EventNoCustomerReply, WaitMinutes: &ten, Actions: acts}, true},
	} {
		if _, err := c.f.Normalize(); (err == nil) != c.ok {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
