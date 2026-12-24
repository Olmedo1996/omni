package email

import (
	"errors"
	"strings"

	"github.com/emersion/go-sasl"
)

// XOAuth2 is the SASL mechanism of Google and Microsoft mail servers (spec 0044).
const XOAuth2 = "XOAUTH2"

// XOAuth2Client is a SASL client that logs in as username with an OAuth access token.
func XOAuth2Client(username, token string) sasl.Client { return &xoauth2Client{username, token} }

type xoauth2Client struct{ username, token string }

func (c *xoauth2Client) Start() (string, []byte, error) {
	return XOAuth2, XOAuth2Response(c.username, c.token), nil
}

// Next answers a challenge: the server sends one only to explain a refusal, and the
// client must answer it with an empty response before the server says no.
func (c *xoauth2Client) Next([]byte) ([]byte, error) { return []byte{}, nil }

// XOAuth2Response is the initial response of the mechanism.
func XOAuth2Response(username, token string) []byte {
	return []byte("user=" + username + "\x01auth=Bearer " + token + "\x01\x01")
}

// ParseXOAuth2 reads an initial response (used by the fake server).
func ParseXOAuth2(resp []byte) (username, token string, err error) {
	var ok bool
	s := string(resp)
	var user, auth string
	for s != "" {
		var part string
		part, s, _ = cut(s, "\x01")
		switch {
		case len(part) > 5 && part[:5] == "user=":
			user = part[5:]
		case len(part) > 12 && part[:12] == "auth=Bearer ":
			auth, ok = part[12:], true
		}
	}
	if user == "" || !ok {
		return "", "", errors.New("email: bad XOAUTH2 response")
	}
	return user, auth, nil
}

func cut(s, sep string) (before, after string, found bool) { return strings.Cut(s, sep) }
