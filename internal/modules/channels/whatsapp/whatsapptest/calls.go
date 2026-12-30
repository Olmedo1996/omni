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
	// SDP is the session description omni sent (its answer at pre_accept and accept, its
	// offer at connect).
	SDP string
	// To is the customer omni calls (connect).
	To string
}

// Permission is a customer's permission to be called, as the fake keeps it.
type Permission struct {
	// Status is no_permission, temporary or permanent.
	Status    string
	ExpiresAt time.Time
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
	next         int
	// permissions by the customer's wa_id or BSUID.
	permissions map[string]Permission
}

// SetCallPermission sets the customer's permission to be called (to is a wa_id or a BSUID).
func (m *Meta) SetCallPermission(to string, p Permission) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.calls.permissions == nil {
		m.calls.permissions = map[string]Permission{}
	}
	m.calls.permissions[to] = p
}

// CallPermissionOf is the customer's permission now: no_permission once a temporary one ended.
func (m *Meta) CallPermissionOf(to string) Permission {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.permissionLocked(to)
}

func (m *Meta) permissionLocked(to string) Permission {
	p, ok := m.calls.permissions[to]
	if !ok || (p.Status == "temporary" && !p.ExpiresAt.After(time.Now())) {
		return Permission{Status: "no_permission"}
	}
	return p
}

// callPermissions answers GET {phone_number_id}/call_permissions?user_wa_id= (or recipient=).
func (m *Meta) callPermissions(w http.ResponseWriter, r *http.Request, token string) {
	if !m.tokenOK(token) {
		writeError(w, http.StatusUnauthorized, 190)
		return
	}
	to := r.URL.Query().Get("user_wa_id")
	if to == "" {
		to = r.URL.Query().Get("recipient")
	}
	if to == "" {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	m.mu.Lock()
	p := m.permissionLocked(to)
	m.mu.Unlock()
	perm := map[string]any{"status": p.Status}
	if p.Status == "temporary" {
		perm["expiration_time"] = p.ExpiresAt.Unix()
	}
	allowed := p.Status != "no_permission"
	writeJSON(w, map[string]any{"messaging_product": "whatsapp", "permission": perm, "actions": []map[string]any{
		{"action_name": "send_call_permission_request", "can_perform_action": !allowed},
		{"action_name": "start_call", "can_perform_action": allowed},
	}})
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
		MessagingProduct string       `json:"messaging_product"`
		CallID           string       `json:"call_id"`
		To               string       `json:"to"`
		Action           string       `json:"action"`
		Session          *callSession `json:"session"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil || body.MessagingProduct != "whatsapp" {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	if body.Action == "connect" {
		m.connect(w, phone, body.To, body.Session)
		return
	}
	if body.CallID == "" {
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

type callSession struct {
	SDPType string `json:"sdp_type"`
	SDP     string `json:"sdp"`
}

// connect starts a call to the customer, as Meta does once they allowed it: 138006 otherwise.
func (m *Meta) connect(w http.ResponseWriter, phone, to string, session *callSession) {
	if to == "" || session == nil || session.SDPType != "offer" || session.SDP == "" {
		writeError(w, http.StatusBadRequest, 100)
		return
	}
	m.mu.Lock()
	if m.calls.refuseAction {
		m.mu.Unlock()
		writeError(w, http.StatusBadRequest, 138002)
		return
	}
	if m.permissionLocked(to).Status == "no_permission" {
		m.mu.Unlock()
		writeError(w, http.StatusBadRequest, CodeNoCallPermission)
		return
	}
	m.calls.next++
	a := CallAction{Phone: phone, CallID: "wacid.OUT" + strconv.Itoa(m.calls.next), Action: "connect", SDP: session.SDP, To: to}
	m.calls.actions = append(m.calls.actions, a)
	hook := m.calls.onAction
	m.mu.Unlock()
	if hook != nil {
		hook(a)
	}
	writeJSON(w, map[string]any{"messaging_product": "whatsapp", "calls": []map[string]any{{"id": a.CallID}}})
}

// CodeNoCallPermission is Meta's error when the customer has not allowed the business to call.
const CodeNoCallPermission = 138006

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
	// Outbound is a call the business started: From is then the customer it calls, and the
	// SDP of a connect is the customer's answer.
	Outbound bool
	// Event is connect (the customer calls, with SDP as the offer) or terminate.
	Event string
	SDP   string
	// Status, Duration, Start and End describe a terminate: COMPLETED or FAILED.
	Status     string
	Duration   int
	Start, End time.Time
	At         time.Time
}

// CallWebhook builds the body of a "calls" webhook for a call.
func CallWebhook(n Number, c Call) []byte {
	call := map[string]any{
		"id": c.ID, "from": c.From, "to": n.DisplayPhoneNumber, "event": c.Event,
		"timestamp": unix(c.At), "direction": "USER_INITIATED",
	}
	sdpType := "offer"
	if c.Outbound {
		call["from"], call["to"], call["direction"] = n.DisplayPhoneNumber, c.From, "BUSINESS_INITIATED"
		sdpType = "answer"
	}
	switch c.Event {
	case "connect":
		call["session"] = map[string]any{"sdp_type": sdpType, "sdp": c.SDP}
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

// CallStatusWebhook builds the body of a "calls" webhook with a state of a call the business
// started: RINGING, ACCEPTED or REJECTED.
func CallStatusWebhook(n Number, callID, to, state string, at time.Time) []byte {
	value := map[string]any{
		"messaging_product": "whatsapp",
		"metadata":          map[string]any{"display_phone_number": n.DisplayPhoneNumber, "phone_number_id": n.PhoneNumberID},
		"statuses": []map[string]any{{"id": callID, "type": "call", "status": state, "timestamp": unix(at),
			"recipient_id": to}},
	}
	b, _ := json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []map[string]any{{"id": n.BusinessAccountID,
			"changes": []map[string]any{{"field": "calls", "value": value}}}},
	})
	return b
}

// PermissionReply is the customer's answer to a request to call them.
type PermissionReply struct {
	WAMID, From, Name string
	Accept, Permanent bool
	// ExpiresAt ends a temporary permission (zero: Meta's seven days).
	ExpiresAt time.Time
	// Context is the wamid of the request it answers.
	Context string
	At      time.Time
}

// PermissionReplyWebhook builds the "messages" webhook of the customer's answer, and records it
// in the fake as Meta does (an accepted permission lets omni call).
func (m *Meta) PermissionReplyWebhook(n Number, r PermissionReply) []byte {
	if r.Accept {
		p := Permission{Status: "temporary", ExpiresAt: r.ExpiresAt}
		if r.Permanent {
			p = Permission{Status: "permanent"}
		} else if p.ExpiresAt.IsZero() {
			p.ExpiresAt = r.At.Add(7 * 24 * time.Hour)
		}
		m.SetCallPermission(r.From, p)
	}
	reply := map[string]any{"response": map[bool]string{true: "accept", false: "reject"}[r.Accept],
		"is_permanent": r.Permanent, "response_source": "user_action"}
	if r.Accept && !r.Permanent {
		exp := r.ExpiresAt
		if exp.IsZero() {
			exp = r.At.Add(7 * 24 * time.Hour)
		}
		reply["expiration_timestamp"] = exp.Unix()
	}
	msg := map[string]any{"from": r.From, "id": r.WAMID, "timestamp": unix(r.At), "type": "interactive",
		"interactive": map[string]any{"type": "call_permission_reply", "call_permission_reply": reply}}
	if r.Context != "" {
		msg["context"] = map[string]any{"id": r.Context}
	}
	value := map[string]any{
		"messaging_product": "whatsapp",
		"metadata":          map[string]any{"display_phone_number": n.DisplayPhoneNumber, "phone_number_id": n.PhoneNumberID},
		"contacts":          []map[string]any{{"profile": map[string]any{"name": r.Name}, "wa_id": r.From}},
		"messages":          []map[string]any{msg},
	}
	b, _ := json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []map[string]any{{"id": n.BusinessAccountID,
			"changes": []map[string]any{{"field": "messages", "value": value}}}},
	})
	return b
}
