package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/csrf"
)

// Cookie names (spec 0003 §5). The __Host- prefix makes the browser refuse them unless
// they are Secure, have Path=/ and no Domain, so no subdomain can set or read them.
// Development over http://localhost cannot use Secure: plain names there.
const (
	sessionCookieSecure = "__Host-omni_session"
	csrfCookieSecure    = "__Host-omni_csrf"
	sessionCookieDev    = "omni_session"
	csrfCookieDev       = "omni_csrf"
	cookieMaxAge        = 30 * 24 * time.Hour
	// Spec 0046: the remembered device, for domain.TrustedDeviceTTL.
	deviceCookieSecure = "__Host-omni_device"
	deviceCookieDev    = "omni_device"
)

// Cookies writes and reads the session and CSRF cookies.
type Cookies struct {
	Secure bool
	Secret []byte
}

// SessionName is the name of the session cookie.
func (c Cookies) SessionName() string {
	if c.Secure {
		return sessionCookieSecure
	}
	return sessionCookieDev
}

// CSRFName is the name of the CSRF cookie.
func (c Cookies) CSRFName() string {
	if c.Secure {
		return csrfCookieSecure
	}
	return csrfCookieDev
}

// DeviceName is the name of the remembered-device cookie (spec 0046).
func (c Cookies) DeviceName() string {
	if c.Secure {
		return deviceCookieSecure
	}
	return deviceCookieDev
}

// setDevice adds the remembered-device cookie, HttpOnly, for its 30 days; an empty token
// deletes it.
func (c Cookies) setDevice(w http.ResponseWriter, token string) {
	if token == "" {
		http.SetCookie(w, c.cookie(c.DeviceName(), "", true, -1))
		return
	}
	http.SetCookie(w, c.cookie(c.DeviceName(), token, true, int(domain.TrustedDeviceTTL.Seconds())))
}

// SessionToken returns the session token of the request, if any.
func (c Cookies) SessionToken(r *http.Request) string {
	ck, err := r.Cookie(c.SessionName())
	if err != nil {
		return ""
	}
	return ck.Value
}

// set adds the session cookie (HttpOnly: JavaScript cannot read it) and the CSRF cookie
// (readable: the dashboard copies it into X-CSRF-Token).
func (c Cookies) set(w http.ResponseWriter, token string, sessionID uuid.UUID) {
	http.SetCookie(w, c.cookie(c.SessionName(), token, true, int(cookieMaxAge.Seconds())))
	http.SetCookie(w, c.cookie(c.CSRFName(), csrf.Token(c.Secret, sessionID), false, int(cookieMaxAge.Seconds())))
}

// SetSession is set for other modules: the sso module opens sessions too (spec 0022).
func (c Cookies) SetSession(w http.ResponseWriter, token string, sessionID uuid.UUID) {
	c.set(w, token, sessionID)
}

// Clear adds cookies that delete both.
func (c Cookies) Clear(w http.ResponseWriter) {
	http.SetCookie(w, c.cookie(c.SessionName(), "", true, -1))
	http.SetCookie(w, c.cookie(c.CSRFName(), "", false, -1))
}

func (c Cookies) cookie(name, value string, httpOnly bool, maxAge int) *http.Cookie {
	// The CSRF cookie is not HttpOnly on purpose (the dashboard reads it) and Secure is
	// off only for development over http://localhost (Auth.SecureCookies).
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: httpOnly, Secure: c.Secure, SameSite: http.SameSiteLaxMode} //nolint:gosec // see above
}

// Strict responses that also write cookies. oapi-codegen strict responses are interfaces
// with a Visit<Operation>Response(w) method: these types implement them, add the
// Set-Cookie headers and then write the body.

type loginOK struct {
	me      Me
	cookies Cookies
	token   string
	session uuid.UUID
}

func (r loginOK) VisitLoginResponse(w http.ResponseWriter) error {
	r.cookies.set(w, r.token, r.session)
	return writeJSON(w, http.StatusOK, r.me)
}

// loginChallenge is the 202 of a login that needs the second step; forget deletes a
// remembered-device cookie that no longer counts (spec 0046).
type loginChallenge struct {
	body    LoginChallenge
	cookies Cookies
	forget  bool
}

func (r loginChallenge) VisitLoginResponse(w http.ResponseWriter) error {
	if r.forget {
		r.cookies.setDevice(w, "")
	}
	return writeJSON(w, http.StatusAccepted, r.body)
}

type loginMFAOK struct {
	body    LoginMFAResult
	cookies Cookies
	token   string
	session uuid.UUID
	// device is the secret of a newly remembered device (spec 0046).
	device string
}

func (r loginMFAOK) VisitLoginMFAResponse(w http.ResponseWriter) error {
	r.cookies.set(w, r.token, r.session)
	if r.device != "" {
		r.cookies.setDevice(w, r.device)
	}
	return writeJSON(w, http.StatusOK, r.body)
}

// forgetDeviceOK deletes the remembered-device cookie when the device forgotten was this
// browser's.
type forgetDeviceOK struct {
	cookies Cookies
	current bool
}

func (r forgetDeviceOK) VisitForgetTrustedDeviceResponse(w http.ResponseWriter) error {
	if r.current {
		r.cookies.setDevice(w, "")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type forgetDevicesOK struct{ cookies Cookies }

func (r forgetDevicesOK) VisitForgetTrustedDevicesResponse(w http.ResponseWriter) error {
	r.cookies.setDevice(w, "")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type logoutOK struct{ cookies Cookies }

func (r logoutOK) VisitLogoutResponse(w http.ResponseWriter) error {
	r.cookies.Clear(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type revokeCurrentOK struct{ cookies Cookies }

func (r revokeCurrentOK) VisitRevokeSessionResponse(w http.ResponseWriter) error {
	r.cookies.Clear(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(b)
	return err
}
