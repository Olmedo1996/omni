package meta

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Olmedo1996/omni/internal/modules/channels"
)

// Public comments of posts (spec 0061): answer one in public, send its author one private
// message, hide or show it.

// ErrBadComment says the id is not one of a Meta comment.
var ErrBadComment = errors.New("meta: invalid comment id")

// commentID is a Facebook comment ("<post>_<comment>") or an Instagram one (digits).
var commentID = regexp.MustCompile(`^[0-9]{3,32}(_[0-9]{3,32})?$`)

// Limits of what omni writes on a comment.
const (
	MaxCommentText = 2000
	// PrivateReplyWindow is how long after a comment its author can get one private reply.
	PrivateReplyWindow = 7 * 24 * time.Hour
)

// ValidCommentID reports whether id can be the id of a comment.
func ValidCommentID(id string) bool { return commentID.MatchString(id) }

func commentFits(text string) bool {
	return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= MaxCommentText
}

// ReplyComment answers a comment in public and returns the id of the new comment.
func (s Sender) ReplyComment(ctx context.Context, comment, text string) (_ string, err error) {
	if !ValidCommentID(comment) {
		return "", ErrBadComment
	}
	if !commentFits(text) {
		return "", ErrBadText
	}
	base, path := s.Client.FacebookURL, comment+"/comments"
	if s.Channel == Instagram {
		base, path = s.Client.InstagramURL, comment+"/replies"
	}
	defer func(start time.Time) { observeSend(ctx, s.Channel, start, err) }(time.Now())
	var out struct {
		ID string `json:"id"`
	}
	if err := s.Client.call(ctx, base, http.MethodPost, path, s.Token, nil, map[string]any{"message": text}, &out); err != nil {
		return "", err
	}
	if out.ID == "" || len(out.ID) > channels.MaxIDLen {
		return "", &Error{Class: ClassUnknown, Status: http.StatusOK}
	}
	return out.ID, nil
}

// PrivateReply sends the author of a comment its one private message (Meta allows one per
// comment, within PrivateReplyWindow). It returns Meta's message id and the author's id in
// direct messages, so that their answer finds the same contact.
func (s Sender) PrivateReply(ctx context.Context, comment, text string) (messageID, recipient string, err error) {
	if !ValidCommentID(comment) {
		return "", "", ErrBadComment
	}
	if !TextFits(s.Channel, text) {
		return "", "", ErrBadText
	}
	base, path, err := s.path()
	if err != nil {
		return "", "", err
	}
	defer func(start time.Time) { observeSend(ctx, s.Channel, start, err) }(time.Now())
	var out sendResponse
	message := map[string]any{"text": text}
	if s.Metadata != "" {
		message["metadata"] = s.Metadata // the echo of the private reply finds omni's message
	}
	body := map[string]any{"recipient": map[string]any{"comment_id": comment}, "message": message}
	if err := s.Client.call(ctx, base, http.MethodPost, path, s.Token, nil, body, &out); err != nil {
		return "", "", err
	}
	if out.MessageID == "" || len(out.MessageID) > channels.MaxIDLen {
		return "", "", &Error{Class: ClassUnknown, Status: http.StatusOK}
	}
	if !validRecipient(out.RecipientID) {
		out.RecipientID = ""
	}
	return out.MessageID, out.RecipientID, nil
}

// HideComment hides (true) or shows (false) a comment on the post.
func (s Sender) HideComment(ctx context.Context, comment string, hidden bool) error {
	if !ValidCommentID(comment) {
		return ErrBadComment
	}
	if s.Channel == Instagram {
		return s.Client.call(ctx, s.Client.InstagramURL, http.MethodPost, comment, s.Token,
			url.Values{"hide": {strconv.FormatBool(hidden)}}, nil, nil)
	}
	return s.Client.call(ctx, s.Client.FacebookURL, http.MethodPost, comment, s.Token, nil,
		map[string]any{"is_hidden": hidden}, nil)
}
