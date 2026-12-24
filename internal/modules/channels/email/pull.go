package email

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/channels"
)

// Puller reads a mailbox for channels (spec 0035 §4): it opens INBOX read-only, takes the
// UIDs after the cursor and turns each message into an inbound event. It never marks mail
// as read, moves or deletes it.
type Puller struct {
	// Tokens renews the token of an OAuth mailbox before it is read (spec 0044).
	Tokens Tokens
	Net    Network
}

var _ channels.Puller = Puller{}

// Key implements channels.Puller.
func (Puller) Key() string { return Key }

// Pull implements channels.Puller.
func (p Puller) Pull(ctx context.Context, in channels.PullInput) (channels.PullResult, error) {
	creds, err := fresh(ctx, p.Tokens, in.Connection.ID, in.Config, in.Credentials)
	if errors.Is(err, ErrLoginFailed) {
		return channels.PullResult{}, channels.ErrPullLogin
	}
	if err != nil {
		return channels.PullResult{}, err
	}
	m := FromAccount(in.Config, creds)
	r, err := p.Net.OpenIMAP(ctx, m.IMAP)
	if err != nil {
		if errors.Is(err, ErrLoginFailed) {
			return channels.PullResult{}, channels.ErrPullLogin
		}
		return channels.PullResult{}, err
	}
	defer r.Close()
	st, err := r.Inbox()
	if err != nil {
		return channels.PullResult{}, err
	}
	state := in.State
	from := uint32(state.NextUID) //nolint:gosec // UIDs are 32-bit (RFC 3501); stored from a uint32
	switch {
	case state.UIDValidity == 0:
		// First reading: what arrived since the mailbox was connected (where INBOX stood
		// then, if it is still the same mailbox), or the last ImportDays days.
		from = st.UIDNext
		if v, u := in.Config[ConfigStartUIDValidity], in.Config[ConfigStartUID]; v == strconv.FormatUint(uint64(st.UIDValidity), 10) && u != "" {
			if n, err := strconv.ParseUint(u, 10, 32); err == nil && n > 0 && uint32(n) < st.UIDNext {
				from = uint32(n)
			}
		}
		if m.ImportDays > 0 {
			uids, err := r.UIDsSince(in.Now.AddDate(0, 0, -m.ImportDays))
			if err != nil {
				return channels.PullResult{}, err
			}
			if len(uids) > 0 {
				from = uids[0]
			}
		}
	case int64(st.UIDValidity) != state.UIDValidity:
		// The server rebuilt the mailbox: read again from the day of the last message; the
		// Message-ID keeps what was already there from being stored twice.
		since := in.Now.AddDate(0, 0, -1)
		if state.LastMessageAt != nil {
			since = *state.LastMessageAt
		}
		uids, err := r.UIDsSince(since)
		if err != nil {
			return channels.PullResult{}, err
		}
		from = st.UIDNext
		if len(uids) > 0 {
			from = uids[0]
		}
	}
	if from == 0 {
		from = 1
	}
	out := channels.PullResult{State: channels.PullState{UIDValidity: int64(st.UIDValidity), NextUID: int64(from), LastMessageAt: state.LastMessageAt}}
	if from >= st.UIDNext && st.UIDNext != 0 {
		return out, nil
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 100
	}
	uids, err := r.UIDsFrom(from, limit+1)
	if err != nil {
		return channels.PullResult{}, err
	}
	if len(uids) > limit {
		uids, out.More = uids[:limit], true
	}
	fetched, err := r.Fetch(uids)
	if err != nil {
		return channels.PullResult{}, err
	}
	for _, f := range fetched {
		out.State.NextUID = max(out.State.NextUID, int64(f.UID)+1)
		e, ok := Event(m, st.UIDValidity, f, in.Now)
		if !ok {
			continue
		}
		out.Events = append(out.Events, e)
		at := e.OccurredAt
		if out.State.LastMessageAt == nil || at.After(*out.State.LastMessageAt) {
			out.State.LastMessageAt = &at
		}
	}
	return out, nil
}

// EventID is the receipt key of a message: the mailbox's UIDVALIDITY and its UID.
func EventID(uidValidity, uid uint32) string {
	return strconv.FormatUint(uint64(uidValidity), 10) + ":" + strconv.FormatUint(uint64(uid), 10)
}

// MediaRef is the reference of a part of a message: where to find it again in the mailbox.
func MediaRef(uidValidity, uid uint32, index int) string {
	return fmt.Sprintf("%d:%d:%d", uidValidity, uid, index)
}

// Event turns a fetched message into the inbound event of channels. Our own mail, a
// message without sender and one omni cannot read are skipped (false); an oversized
// message becomes a note saying so, so it is not lost silently.
func Event(m Mailbox, uidValidity uint32, f Fetched, now time.Time) (channels.InboundEvent, bool) {
	e := channels.InboundEvent{EventID: EventID(uidValidity, f.UID), Kind: channels.KindMessage, OccurredAt: now}
	if f.Raw == nil {
		return e, false
	}
	p, err := Parse(f.Raw)
	if err != nil || p.Own || p.From.Address == m.Address {
		return e, false
	}
	e.ContactRef = p.From.Address
	e.ContactName = p.From.Name
	e.MessageID = p.MessageID
	if e.MessageID == "" || len(e.MessageID) > channels.MaxIDLen {
		e.MessageID = "uid:" + e.EventID // a message without (or with a huge) Message-ID
	}
	if !p.Date.IsZero() && p.Date.Before(now.Add(time.Hour)) {
		e.OccurredAt = p.Date
	}
	body := p.Reply
	if body == "" && p.Subject != "" {
		body = p.Subject
	}
	e.Text = BodyFor(body)
	email := &channels.InboundEmail{
		Subject: p.Subject, From: p.From.Address, FromName: p.From.Name, To: p.To, Cc: p.Cc,
		HeaderMessageID: p.MessageID, InReplyTo: p.InReplyTo, References: p.References,
		AutoReply: p.AutoReply, Bounce: p.Bounce, HTML: p.HTML, HasRemoteImages: p.HasRemoteImages,
	}
	if !p.Date.IsZero() {
		d := p.Date
		email.SentAt = &d
	}
	e.Email = email
	for _, part := range p.Parts {
		if len(e.Media) >= channels.MaxMedia {
			break
		}
		e.Media = append(e.Media, channels.InboundMedia{
			Ref: MediaRef(uidValidity, f.UID, part.Index), Filename: part.Filename, MimeType: part.MimeType, Size: part.Size,
			Class: classOf(part.MimeType),
		})
	}
	if e.Text == "" && len(e.Media) > 0 {
		e.ContentType = contentOf(e.Media[0].Class)
	}
	return e, true
}

func classOf(mime string) string {
	switch {
	case len(mime) >= 6 && mime[:6] == "image/":
		return "image"
	case len(mime) >= 6 && mime[:6] == "audio/":
		return "audio"
	case len(mime) >= 6 && mime[:6] == "video/":
		return "video"
	}
	return "document"
}

func contentOf(class string) string {
	switch class {
	case "image":
		return channels.ContentImage
	case "audio":
		return channels.ContentAudio
	case "video":
		return channels.ContentVideo
	}
	return channels.ContentDocument
}

// parseMediaRef reads a MediaRef.
func parseMediaRef(ref string) (uidValidity, uid uint32, index int, ok bool) {
	parts := strings.Split(ref, ":")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	v, err1 := strconv.ParseUint(parts[0], 10, 32)
	u, err2 := strconv.ParseUint(parts[1], 10, 32)
	i, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || u == 0 || i < 1 {
		return 0, 0, 0, false
	}
	return uint32(v), uint32(u), i, true
}

// Download reads one attachment again from the mailbox (spec 0035 §4): the message by its
// UID, then the part. It is channels.ErrMediaGone when the reference is not of this
// mailbox any more (UIDVALIDITY changed, message deleted) and a *channels.MediaTooLargeError
// when the part is over maxBytes. It uses the network: never inside a transaction.
func (n Network) Download(ctx context.Context, s Server, ref string, maxBytes int64) (channels.Download, error) {
	validity, uid, index, ok := parseMediaRef(ref)
	if !ok {
		return channels.Download{}, channels.ErrMediaGone
	}
	r, err := n.OpenIMAP(ctx, s)
	if err != nil {
		return channels.Download{}, err
	}
	defer r.Close()
	st, err := r.Inbox()
	if err != nil {
		return channels.Download{}, err
	}
	if st.UIDValidity != validity {
		return channels.Download{}, channels.ErrMediaGone
	}
	got, err := r.Fetch([]uint32{uid})
	if err != nil {
		return channels.Download{}, err
	}
	if len(got) == 0 || got[0].Raw == nil {
		return channels.Download{}, channels.ErrMediaGone
	}
	body, ct, err := ExtractPart(got[0].Raw, index)
	if err != nil {
		return channels.Download{}, channels.ErrMediaGone
	}
	if maxBytes > 0 && int64(len(body)) > maxBytes {
		return channels.Download{}, &channels.MediaTooLargeError{MaxBytes: maxBytes}
	}
	return channels.Download{Body: io.NopCloser(bytes.NewReader(body)), MimeType: ct, Size: int64(len(body))}, nil
}
