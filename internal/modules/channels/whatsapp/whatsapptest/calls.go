package whatsapptest

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// CallAction is a call action omni sent to POST {phone_number_id}/calls (spec 0069).
type CallAction struct {
	Phone, CallID, Action string
	// SDP is the session description omni sent (pre_accept and accept).
	SDP string
}

// CallSettings is a calling settings change omni sent to POST {phone_number_id}/settings,
// as raw JSON of its "calling" object.
type CallSettings struct {
	Phone   string
	Calling json.RawMessage
}

type callState struct {
	actions      []CallAction
	settings     []CallSettings
	refuseAction bool
	refuseSet    bool
	onAction     func(CallAction)
}

// CallActions returns the call actions received so far, oldest first.
func (m *Meta) CallActions() []CallAction {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]CallAction(nil), m.calls.actions...)
}

// CallSettingsSent returns the calling settings received so far, oldest first.
func (m *Meta) CallSettingsSent() []CallSettings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]CallSettings(nil), m.calls.settings...)
}

// RefuseCallActions makes the fake refuse (true) every call action with an error.
func (m *Meta) RefuseCallActions(on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls.refuseAction = on
}

// RefuseCallSettings makes the fake refuse (true) every calling settings change, as Meta does
// for a number without calling.
func (m *Meta) RefuseCallSettings(on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls.refuseSet = on
}

// OnCallAction runs f, outside the fake's lock, for each call action it accepts.
func (m *Meta) OnCallAction(f func(CallAction)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls.onAction = f
}

func (m *Meta) callAction(w http.ResponseWriter, r *http.Request, phone, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	var body struct {
		MessagingProduct string `json:"messaging_product"`
		CallID           string `json:"call_id"`
		Action           string `json:"action"`
		Session          *struct {
			SDPType string `json:"sdp_type"`
			SDP     string `json:"sdp"`
		} `json:"session"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil || body.MessagingProduct != "whatsapp" || body.CallID == "" {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	switch body.Action {
	case "pre_accept", "accept":
		if body.Session == nil || body.Session.SDPType != "answer" || body.Session.SDP == "" {
			writeError(w, http.StatusBadRequest, 100)
			return
		}
	case "reject", "terminate":
	default:
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	a := CallAction{Phone: phone, CallID: body.CallID, Action: body.Action}
	if body.Session != nil {
		a.SDP = body.Session.SDP
	}
	m.mu.Lock()
	if m.calls.refuseAction {
		m.mu.Unlock()
		writeError(w, http.StatusBadRequest, 138002)
		return
	}
	m.calls.actions = append(m.calls.actions, a)
	hook := m.calls.onAction
	m.mu.Unlock()
	if hook != nil {
		hook(a)
	}
	writeJSON(w, map[string]any{"messaging_product": "whatsapp", "success": true})
}

func (m *Meta) setSettings(w http.ResponseWriter, r *http.Request, phone, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	var body struct {
		Calling json.RawMessage `json:"calling"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil || len(body.Calling) == 0 {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.calls.refuseSet {
		writeError(w, http.StatusBadRequest, 138018)
		return
	}
	m.calls.settings = append(m.calls.settings, CallSettings{Phone: phone, Calling: body.Calling})
	writeJSON(w, map[string]any{"success": true})
}

// Call is a call event a customer's phone sends through Meta.
type Call struct {
	ID   string
	From string // the customer's number (wa_id)
	Name string
	// Event is connect (the customer calls, with SDP as the offer) or terminate.
	Event string
	SDP   string
	// Status, Duration, Start and End describe a terminate: COMPLETED or FAILED.
	Status     string
	Duration   int
	Start, End time.Time
	At         time.Time
}

// CallWebhook builds the body of a "calls" webhook for a call the customer started.
func CallWebhook(n Number, c Call) []byte {
	call := map[string]any{
		"id": c.ID, "from": c.From, "to": n.DisplayPhoneNumber, "event": c.Event,
		"timestamp": unix(c.At), "direction": "USER_INITIATED",
	}
	switch c.Event {
	case "connect":
		call["session"] = map[string]any{"sdp_type": "offer", "sdp": c.SDP}
	case "terminate":
		status := c.Status
		if status == "" {
			status = "COMPLETED"
		}
		call["status"] = status
		if !c.Start.IsZero() {
			call["start_time"] = strconv.FormatInt(c.Start.Unix(), 10)
			call["end_time"] = unix(c.End)
			call["duration"] = c.Duration
		}
	}
	value := map[string]any{
		"messaging_product": "whatsapp",
		"metadata":          map[string]any{"display_phone_number": n.DisplayPhoneNumber, "phone_number_id": n.PhoneNumberID},
		"contacts":          []map[string]any{{"profile": map[string]any{"name": c.Name}, "wa_id": c.From}},
		"calls":             []map[string]any{call},
	}
	b, _ := json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []map[string]any{{"id": n.BusinessAccountID,
			"changes": []map[string]any{{"field": "calls", "value": value}}}},
	})
	return b
}
