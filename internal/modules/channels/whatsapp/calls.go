package whatsapp

import (
	"context"
	"net/http"
	"strings"
)

// Call actions of the Cloud API calling endpoint (spec 0069).
const (
	CallPreAccept = "pre_accept"
	CallAccept    = "accept"
	CallReject    = "reject"
	CallTerminate = "terminate"
	CallConnect   = "connect"
)

// CodeNoCallPermission is Meta's answer when the customer has not allowed the business to call.
const CodeNoCallPermission = 138006

type callSession struct {
	SDPType string `json:"sdp_type"`
	SDP     string `json:"sdp"`
}

type callRequest struct {
	MessagingProduct string       `json:"messaging_product"`
	CallID           string       `json:"call_id,omitempty"`
	To               string       `json:"to,omitempty"`
	Action           string       `json:"action"`
	Session          *callSession `json:"session,omitempty"`
}

// CallAction answers, rejects or ends a call: POST {phone_number_id}/calls. sdp is the answer
// of pre_accept and accept, empty for reject and terminate.
func (c *Client) CallAction(ctx context.Context, token, phoneNumberID, callID, action, sdp string) error {
	req := callRequest{MessagingProduct: "whatsapp", CallID: callID, Action: action}
	if sdp != "" {
		req.Session = &callSession{SDPType: "answer", SDP: sdp}
	}
	return c.call(ctx, http.MethodPost, phoneNumberID+"/calls", token, nil, req, nil)
}

// StartCall calls a customer with the offer of the agent's browser and returns Meta's id of
// the call; the answer comes later by webhook.
func (c *Client) StartCall(ctx context.Context, token, phoneNumberID, to, sdp string) (string, error) {
	req := callRequest{MessagingProduct: "whatsapp", To: to, Action: CallConnect, Session: &callSession{SDPType: "offer", SDP: sdp}}
	var out struct {
		Calls []struct {
			ID string `json:"id"`
		} `json:"calls"`
	}
	if err := c.call(ctx, http.MethodPost, phoneNumberID+"/calls", token, nil, req, &out); err != nil {
		return "", err
	}
	if len(out.Calls) == 0 || out.Calls[0].ID == "" {
		return "", &Error{Class: ClassUnknown}
	}
	return out.Calls[0].ID, nil
}

// CallHours are the hours when Meta puts the customers' calls through: per day of the week
// (MONDAY…SUNDAY), up to two ranges of "HHMM" times.
type CallHours struct {
	TimeZone string
	Weekly   []CallRange
}

// CallRange is one range of a day.
type CallRange struct {
	Day         string `json:"day_of_week"`
	Open, Close string `json:"-"`
}

// CallSettings are the calling settings of a number omni changes.
type CallSettings struct {
	Enabled bool
	// Hours nil turns the hours off (calls at any time).
	Hours *CallHours
	// CallbackPermission asks the customer, after they call, whether the business may call back.
	CallbackPermission bool
}

func enabled(b bool) string {
	if b {
		return "ENABLED"
	}
	return "DISABLED"
}

// SetCallSettings changes the calling settings of the number: POST {phone_number_id}/settings.
func (c *Client) SetCallSettings(ctx context.Context, token, phoneNumberID string, s CallSettings) error {
	type rangeOut struct {
		Day   string `json:"day_of_week"`
		Open  string `json:"open_time"`
		Close string `json:"close_time"`
	}
	type hoursOut struct {
		Status   string     `json:"status"`
		TimeZone string     `json:"timezone_id,omitempty"`
		Weekly   []rangeOut `json:"weekly_operating_hours,omitempty"`
	}
	hours := hoursOut{Status: "DISABLED"}
	if s.Hours != nil && len(s.Hours.Weekly) > 0 {
		hours = hoursOut{Status: "ENABLED", TimeZone: s.Hours.TimeZone}
		for _, r := range s.Hours.Weekly {
			hours.Weekly = append(hours.Weekly, rangeOut{Day: strings.ToUpper(r.Day), Open: r.Open, Close: r.Close})
		}
	}
	body := map[string]any{"calling": map[string]any{
		"status":                     enabled(s.Enabled),
		"call_hours":                 hours,
		"callback_permission_status": enabled(s.CallbackPermission),
	}}
	return c.call(ctx, http.MethodPost, phoneNumberID+"/settings", token, nil, body, nil)
}
