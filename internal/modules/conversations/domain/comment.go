package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ContentComment is a public comment on a post of the account (spec 0061): an incoming
// message whose Comment says where it was written.
const ContentComment = "comment"

// Comment replies (spec 0061): how an answer to a comment went out.
const (
	CommentReplyPublic  = "public"
	CommentReplyPrivate = "private"
)

// Limits of the answers to a comment (spec 0061 §5).
const (
	MaxPublicReplyLen  = 2000
	MaxPrivateReplyLen = 1000
	// PrivateReplyWindow is how long after the comment its author can get the private reply.
	PrivateReplyWindow = 7 * 24 * time.Hour
)

var (
	// ErrNotAComment says the message is not a comment of a post.
	ErrNotAComment = errors.New("conversations: the message is not a comment")
	// ErrPrivateReplyUsed says the comment already has its private reply.
	ErrPrivateReplyUsed = errors.New("conversations: the comment already has its private reply")
	// ErrPrivateReplyExpired says that more than PrivateReplyWindow passed since the comment.
	ErrPrivateReplyExpired = errors.New("conversations: the time for a private reply has passed")
)

// Comment is the post side of a comment message (spec 0061 §8).
type Comment struct {
	PostRef   string
	PostURL   string
	ParentRef string
	Hidden    bool
	// PrivateReplyID is the message that answered it privately, nil while none did.
	PrivateReplyID *uuid.UUID
}

// PrivateReplyUntil is when the comment written at stops taking a private reply.
func PrivateReplyUntil(at time.Time) time.Time { return at.Add(PrivateReplyWindow) }

// CheckPrivateReply says whether a comment written at can still get its private reply now.
func (c Comment) CheckPrivateReply(at, now time.Time) error {
	if c.PrivateReplyID != nil {
		return ErrPrivateReplyUsed
	}
	if !now.Before(PrivateReplyUntil(at)) {
		return ErrPrivateReplyExpired
	}
	return nil
}

// ValidateCommentReply checks the text of an answer to a comment.
func ValidateCommentReply(body, kind string) error {
	limit := MaxPublicReplyLen
	if kind == CommentReplyPrivate {
		limit = MaxPrivateReplyLen
	}
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > limit {
		return ErrInvalidMessage
	}
	return nil
}
