package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNormalizeConditions(t *testing.T) {
	inbox := uuid.New()
	ok := Fields{Name: " Facturas ", Event: EventMessageReceived, Actions: []Action{{Type: ActionAddTags, Tags: []string{"Facturación"}}},
		Conditions: Group{Match: MatchAll, Conditions: []Condition{{Field: FieldInbox, Op: OpIn, Values: []string{inbox.String()}}},
			Groups: []Group{{Match: MatchAny, Conditions: []Condition{
				{Field: FieldMessageText, Op: OpContainsAny, Values: []string{"factura", " factura "}},
				{Field: FieldMessageText, Op: OpContainsAny, Values: []string{"pago"}},
			}}}}}
	n, err := ok.Normalize()
	if err != nil {
		t.Fatalf("valid rule: %v", err)
	}
	if n.Name != "Facturas" || len(n.Conditions.Groups[0].Conditions[0].Values) != 1 || n.Actions[0].Tags[0] != "facturación" {
		t.Fatalf("not normalised: %+v", n)
	}
	for name, f := range map[string]Fields{
		"message field on another event": {Name: "x", Event: EventConversationCreated, Actions: ok.Actions,
			Conditions: Group{Conditions: []Condition{{Field: FieldMessageText, Op: OpContainsAny, Values: []string{"a"}}}}},
		"too deep": {Name: "x", Event: EventConversationCreated, Actions: ok.Actions,
			Conditions: Group{Groups: []Group{{Groups: []Group{{}}}}}},
		"unknown op": {Name: "x", Event: EventConversationCreated, Actions: ok.Actions,
			Conditions: Group{Conditions: []Condition{{Field: FieldStatus, Op: OpContains, Values: []string{"open"}}}}},
		"bad enum": {Name: "x", Event: EventConversationCreated, Actions: ok.Actions,
			Conditions: Group{Conditions: []Condition{{Field: FieldStatus, Op: OpIn, Values: []string{"closed"}}}}},
		"values on none": {Name: "x", Event: EventConversationCreated, Actions: ok.Actions,
			Conditions: Group{Conditions: []Condition{{Field: FieldAssignee, Op: OpNone, Values: []string{"x"}}}}},
		"no actions":         {Name: "x", Event: EventConversationCreated},
		"resolve not last":   {Name: "x", Event: EventConversationCreated, Actions: []Action{{Type: ActionResolve}, {Type: ActionUnassign}}},
		"resolve and snooze": {Name: "x", Event: EventConversationCreated, Actions: []Action{{Type: ActionSnooze, Hours: 2}, {Type: ActionResolve}}},
		"no name":            {Event: EventConversationCreated, Actions: ok.Actions},
	} {
		if _, err := f.Normalize(); err == nil {
			t.Errorf("%s: accepted", name)
		} else if ve := (*ValidationError)(nil); !errors.As(err, &ve) {
			t.Errorf("%s: %v is not a validation error", name, err)
		}
	}
	var many []Condition
	for range MaxConditions + 1 {
		many = append(many, Condition{Field: FieldStatus, Op: OpIn, Values: []string{"open"}})
	}
	if _, err := (Fields{Name: "x", Event: EventConversationCreated, Actions: ok.Actions, Conditions: Group{Conditions: many}}).Normalize(); err == nil {
		t.Error("more than 20 conditions accepted")
	}
}

func TestMatches(t *testing.T) {
	inbox, ana, gone := uuid.New(), uuid.New(), uuid.New()
	f := Facts{InboxID: inbox, Channel: "whatsapp", Status: "open", Priority: "none", Tags: []string{"vip"},
		AssigneeID: &ana, HasMessage: true, MessageText: "Necesito mi FACTURA de marzo", ContactEmail: "beto@example.com"}
	cases := []struct {
		name string
		g    Group
		want bool
	}{
		{"empty matches", Group{}, true},
		{"accents and case", Group{Conditions: []Condition{{Field: FieldMessageText, Op: OpContainsAny, Values: []string{"factúra"}}}}, true},
		{"contains none", Group{Conditions: []Condition{{Field: FieldMessageText, Op: OpContainsNon, Values: []string{"factura"}}}}, false},
		{"starts with", Group{Conditions: []Condition{{Field: FieldMessageText, Op: OpStartsWith, Values: []string{"necesito"}}}}, true},
		{"all fails on one", Group{Match: MatchAll, Conditions: []Condition{
			{Field: FieldChannel, Op: OpIn, Values: []string{"whatsapp"}},
			{Field: FieldStatus, Op: OpIn, Values: []string{"resolved"}},
		}}, false},
		{"any passes on one", Group{Match: MatchAny, Conditions: []Condition{
			{Field: FieldChannel, Op: OpIn, Values: []string{"telegram"}},
			{Field: FieldTags, Op: OpHasAny, Values: []string{"vip"}},
		}}, true},
		{"A and (B or C)", Group{Match: MatchAll, Conditions: []Condition{{Field: FieldInbox, Op: OpIn, Values: []string{inbox.String()}}},
			Groups: []Group{{Match: MatchAny, Conditions: []Condition{
				{Field: FieldMessageText, Op: OpContainsAny, Values: []string{"pago"}},
				{Field: FieldMessageText, Op: OpContainsAny, Values: []string{"factura"}},
			}}}}, true},
		{"assignee none", Group{Conditions: []Condition{{Field: FieldAssignee, Op: OpNone}}}, false},
		{"team none", Group{Conditions: []Condition{{Field: FieldTeam, Op: OpNone}}}, true},
		{"contact email contains", Group{Conditions: []Condition{{Field: FieldContactEmail, Op: OpContains, Values: []string{"EXAMPLE"}}}}, true},
		{"contact phone absent", Group{Conditions: []Condition{{Field: FieldContactPhone, Op: OpAbsent}}}, true},
		{"outside hours", Group{Conditions: []Condition{{Field: FieldBusinessHours, Op: OpIs, Values: []string{"outside"}}}}, true},
	}
	for _, c := range cases {
		if got := c.g.Matches(f); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
	// A condition naming a deleted inbox never matches, whatever the operator.
	f.Missing = map[uuid.UUID]bool{gone: true}
	notIn := Group{Conditions: []Condition{{Field: FieldInbox, Op: OpNotIn, Values: []string{gone.String()}}}}
	if notIn.Matches(f) || !notIn.Broken(f.Missing) {
		t.Error("a broken condition matched")
	}
	// Without the message, message conditions are false.
	f.HasMessage = false
	if (Group{Conditions: []Condition{{Field: FieldMessageText, Op: OpContainsNon, Values: []string{"x"}}}}).Matches(f) {
		t.Error("message condition matched without a message")
	}
}

func TestSchedule(t *testing.T) {
	loc, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Skip("no time zone data")
	}
	week := Schedule{{Mode: DayClosed}}
	for range 5 {
		week = append(week, Day{Mode: DayRange, Opens: "09:00", Closes: "18:00"})
	}
	week = append(week, Day{Mode: DayClosed})
	if _, err := (AutoReplies{Hours: week}).Normalize(func(string) error { return nil }); err != nil {
		t.Fatalf("valid week: %v", err)
	}
	if _, err := (AutoReplies{Hours: Schedule{{Mode: DayRange, Opens: "18:00", Closes: "09:00"}, {}, {}, {}, {}, {}, {}}}).Normalize(func(string) error { return nil }); err == nil {
		t.Error("closing before opening accepted")
	}
	// Friday 2026-12-18 at 21:30 in Buenos Aires (00:30 UTC on Saturday).
	fri := time.Date(2026, 12, 19, 0, 30, 0, 0, time.UTC)
	if week.Inside(fri, loc) {
		t.Error("21:30 inside")
	}
	if !week.Inside(time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC), loc) { // 10:00 local
		t.Error("10:00 outside")
	}
	next, ok := week.NextOpening(fri, loc)
	if !ok || !next.Equal(time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)) { // Monday 09:00 local
		t.Errorf("next opening %v %v", next, ok)
	}
	if day := Today(fri, loc); day.Day() != 18 {
		t.Errorf("local day %v", day)
	}
	closed := Schedule{{Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}}
	if _, ok := closed.NextOpening(fri, loc); ok {
		t.Error("a week always closed has an opening")
	}
	if !(Schedule{}).Inside(fri, loc) {
		t.Error("no schedule is not always open")
	}
}

func TestWorkingSeconds(t *testing.T) {
	loc, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Skip("no time zone data")
	}
	week := Schedule{{Mode: DayClosed}}
	for range 5 {
		week = append(week, Day{Mode: DayRange, Opens: "09:00", Closes: "18:00"})
	}
	week = append(week, Day{Mode: DayClosed})
	at := func(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, loc) }
	cases := []struct {
		name     string
		from, to time.Time
		want     float64
	}{
		{"inside one day", at(2026, 12, 18, 10, 0), at(2026, 12, 18, 10, 30), 30 * 60},
		{"before opening", at(2026, 12, 18, 7, 0), at(2026, 12, 18, 9, 15), 15 * 60},
		{"over the weekend", at(2026, 12, 18, 17, 0), at(2026, 12, 21, 10, 0), 2 * 3600},
		{"all closed", at(2026, 12, 19, 10, 0), at(2026, 12, 20, 10, 0), 0},
		{"backwards", at(2026, 12, 18, 11, 0), at(2026, 12, 18, 10, 0), 0},
	}
	for _, c := range cases {
		if got := week.WorkingSeconds(c.from, c.to, loc); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if got := (Schedule{}).WorkingSeconds(at(2026, 12, 19, 10, 0), at(2026, 12, 19, 11, 0), loc); got != 3600 {
		t.Errorf("always open: %v", got)
	}
	// A day of summer time in Madrid (2026-03-29 has 23 hours): all day open counts 23 h.
	mad, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Skip("no time zone data")
	}
	all := Schedule{{Mode: DayAllDay}, {Mode: DayAllDay}, {Mode: DayAllDay}, {Mode: DayAllDay}, {Mode: DayAllDay}, {Mode: DayAllDay}, {Mode: DayAllDay}}
	d := time.Date(2026, 3, 29, 0, 0, 0, 0, mad)
	if got := all.WorkingSeconds(d, time.Date(2026, 3, 30, 0, 0, 0, 0, mad), mad); got != 23*3600 {
		t.Errorf("summer time day: %v", got)
	}
}

func TestAddWorkingSeconds(t *testing.T) {
	loc, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Skip("no time zone data")
	}
	week := Schedule{{Mode: DayClosed}}
	for range 5 {
		week = append(week, Day{Mode: DayRange, Opens: "09:00", Closes: "18:00"})
	}
	week = append(week, Day{Mode: DayClosed})
	at := func(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, loc) }
	cases := []struct {
		name string
		from time.Time
		secs float64
		want time.Time
	}{
		{"inside one day", at(2026, 12, 18, 10, 0), 15 * 60, at(2026, 12, 18, 10, 15)},
		{"before opening", at(2026, 12, 18, 7, 0), 15 * 60, at(2026, 12, 18, 9, 15)},
		{"over the weekend", at(2026, 12, 18, 17, 30), 3600, at(2026, 12, 21, 9, 30)},
		{"from a closed day", at(2026, 12, 19, 10, 0), 60, at(2026, 12, 21, 9, 1)},
		{"exactly the closing", at(2026, 12, 18, 17, 0), 3600, at(2026, 12, 18, 18, 0)},
	}
	for _, c := range cases {
		got, ok := week.AddWorkingSeconds(c.from, c.secs, loc)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%s: %v %v, want %v", c.name, got, ok, c.want)
		}
		// The inverse of WorkingSeconds.
		if back := week.WorkingSeconds(c.from, got, loc); back != c.secs {
			t.Errorf("%s: back %v, want %v", c.name, back, c.secs)
		}
	}
	if got, _ := (Schedule{}).AddWorkingSeconds(at(2026, 12, 19, 10, 0), 3600, loc); !got.Equal(at(2026, 12, 19, 11, 0)) {
		t.Errorf("always open: %v", got)
	}
	closed := Schedule{{Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}, {Mode: DayClosed}}
	if _, ok := closed.AddWorkingSeconds(at(2026, 12, 19, 10, 0), 60, loc); ok {
		t.Error("never open has no instant")
	}
}

func TestSLARules(t *testing.T) {
	policy := uuid.New()
	missed := Fields{Name: "SLA vencido", Event: EventSLAMissed,
		Conditions: Group{Conditions: []Condition{{Field: FieldSLATarget, Op: OpIn, Values: []string{"first_response"}}}},
		Actions:    []Action{{Type: ActionApplySLA, PolicyID: &policy}, {Type: ActionSetPriority, Priority: "urgent"}}}
	n, err := missed.Normalize()
	if err != nil {
		t.Fatalf("valid SLA rule: %v", err)
	}
	if refs := ActionRefs(n.Actions); len(refs.Policies) != 1 || refs.Policies[0] != policy {
		t.Fatalf("policy not referenced: %+v", refs)
	}
	for name, f := range map[string]Fields{
		"sla target on another event": {Name: "x", Event: EventConversationCreated, Actions: missed.Actions,
			Conditions: Group{Conditions: []Condition{{Field: FieldSLATarget, Op: OpIn, Values: []string{"resolution"}}}}},
		"unknown target": {Name: "x", Event: EventSLAMissed, Actions: missed.Actions,
			Conditions: Group{Conditions: []Condition{{Field: FieldSLATarget, Op: OpIn, Values: []string{"breakfast"}}}}},
		"apply without policy": {Name: "x", Event: EventConversationCreated, Actions: []Action{{Type: ActionApplySLA}}},
		"apply twice": {Name: "x", Event: EventConversationCreated,
			Actions: []Action{{Type: ActionApplySLA, PolicyID: &policy}, {Type: ActionApplySLA, PolicyID: &policy}}},
	} {
		if _, err := f.Normalize(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c := n.Conditions
	if !c.Matches(Facts{SLATarget: "first_response"}) || c.Matches(Facts{SLATarget: "resolution"}) || c.Matches(Facts{}) {
		t.Error("sla_target does not match the missed target")
	}
}

// Spec 0040: ai_classify takes no parameters, keeps nothing a client sends with it and runs
// at most once per rule.
func TestAIClassifyAction(t *testing.T) {
	f := Fields{Name: "IA", Event: EventConversationCreated,
		Actions: []Action{{Type: ActionAIClassify, Body: "ignored", Tags: []string{"x"}}, {Type: ActionSetPriority, Priority: "low"}}}
	n, err := f.Normalize()
	if err != nil {
		t.Fatalf("rejected: %v", err)
	}
	if got := n.Actions[0]; got.Type != ActionAIClassify || got.Body != "" || got.Tags != nil {
		t.Fatalf("parameters kept: %+v", got)
	}
	twice := Fields{Name: "IA", Event: EventConversationCreated, Actions: []Action{{Type: ActionAIClassify}, {Type: ActionAIClassify}}}
	if _, err := twice.Normalize(); err == nil {
		t.Error("two classifications in one rule accepted")
	}
}

// Spec 0062: a rule's message may carry options, and a condition reads the chosen one.
func TestOptionsActionAndChosenCondition(t *testing.T) {
	acts, err := NormalizeActions([]Action{{Type: ActionSendMessage, Body: "¿Qué necesitas?",
		Options: &Options{Items: []Option{{Title: " Ventas "}, {Title: "Pagos", Description: "Facturas"}}}}})
	if err != nil || acts[0].Options == nil || acts[0].Options.Items[0].Title != "Ventas" {
		t.Fatalf("actions = %+v, %v", acts, err)
	}
	for name, a := range map[string]Action{
		"on a note":  {Type: ActionAddNote, Body: "x", Options: &Options{Items: []Option{{Title: "a"}}}},
		"none":       {Type: ActionSendMessage, Body: "x", Options: &Options{}},
		"duplicate":  {Type: ActionSendMessage, Body: "x", Options: &Options{Items: []Option{{Title: "Sí"}, {Title: "si"}}}},
		"long title": {Type: ActionSendMessage, Body: "x", Options: &Options{Items: []Option{{Title: "un título muy muy largo"}}}},
	} {
		if _, err := NormalizeActions([]Action{a}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	in := Condition{Field: FieldChosenOption, Op: OpIn, Values: []string{"pagos"}}
	if !in.Matches(Facts{HasMessage: true, ChosenOption: "Pagos"}) {
		t.Error("in: the chosen option matches regardless of case")
	}
	if in.Matches(Facts{HasMessage: true, ChosenOption: "Ventas"}) || in.Matches(Facts{HasMessage: true}) {
		t.Error("in: another option or none does not match")
	}
	present := Condition{Field: FieldChosenOption, Op: OpPresent}
	if !present.Matches(Facts{HasMessage: true, ChosenOption: "x"}) || present.Matches(Facts{HasMessage: true}) {
		t.Error("present")
	}
}

// Spec 0075: the tone condition reads the last tone, urgent for a reading with urgency, and
// absent before any reading.
func TestToneCondition(t *testing.T) {
	in := func(op string, v ...string) Group {
		return Group{Conditions: []Condition{{Field: FieldTone, Op: op, Values: v}}}
	}
	upset := Facts{Tone: "negative"}
	urgent := Facts{Tone: "neutral", ToneUrgent: true}
	none := Facts{}
	cases := []struct {
		name string
		g    Group
		f    Facts
		want bool
	}{
		{"negative in negative", in(OpIn, "negative"), upset, true},
		{"negative is not urgent", in(OpIn, "urgent"), upset, false},
		{"urgency matches urgent", in(OpIn, "urgent"), urgent, true},
		{"not negative", in(OpNotIn, "negative"), urgent, true},
		{"not urgent fails with urgency", in(OpNotIn, "urgent"), urgent, false},
		{"no reading matches no tone", in(OpIn, "positive", "neutral", "negative", "urgent"), none, false},
		{"no reading is not in a not_in", in(OpNotIn, "negative"), none, false},
		{"absent before a reading", in(OpAbsent), none, true},
		{"absent after a reading", in(OpAbsent), upset, false},
	}
	for _, c := range cases {
		if got := c.g.Matches(c.f); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	n := 0
	if _, err := in(OpIn, "angry").normalize(EventToneChanged, 0, &n, "conditions"); err == nil {
		t.Error("an unknown tone must be refused")
	}
	n = 0
	if _, err := in(OpIn, "urgent").normalize(EventMessageReceived, 0, &n, "conditions"); err != nil {
		t.Errorf("any event may test the tone: %v", err)
	}
	if !EventToneChanged.Valid() {
		t.Error("tone_changed is an event")
	}
}

func TestDealStageCondition(t *testing.T) {
	won, open := uuid.New(), uuid.New()
	in := func(op string, v ...string) Group {
		return Group{Conditions: []Condition{{Field: FieldDealStage, Op: op, Values: v}}}
	}
	moved := Facts{DealStage: &won}
	if !in(OpIn, won.String()).Matches(moved) {
		t.Error("the stage it moved to must match")
	}
	if in(OpIn, open.String()).Matches(moved) {
		t.Error("another stage must not match")
	}
	if !in(OpNotIn, open.String()).Matches(moved) {
		t.Error("not_in another stage must match")
	}
	if in(OpIn, won.String()).Matches(Facts{}) || in(OpNotIn, open.String()).Matches(Facts{}) {
		t.Error("without a move nothing matches")
	}
	n := 0
	if _, err := in(OpIn, won.String()).normalize(EventDealStageChanged, 0, &n, "conditions"); err != nil {
		t.Errorf("deal_stage with its event: %v", err)
	}
	n = 0
	if _, err := in(OpIn, won.String()).normalize(EventConversationCreated, 0, &n, "conditions"); err == nil {
		t.Error("deal_stage with another event must be refused")
	}
	n = 0
	if _, err := in(OpIn, "nope").normalize(EventDealStageChanged, 0, &n, "conditions"); err == nil {
		t.Error("a stage that is no id must be refused")
	}
}
