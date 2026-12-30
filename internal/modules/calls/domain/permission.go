package domain

import (
	"time"

	"github.com/google/uuid"
)

// PermissionStatus is whether the customer lets the business call them (spec 0069 part 2).
type PermissionStatus string

// The states of a permission. Meta decides; omni keeps the last state it saw.
const (
	PermissionNone      PermissionStatus = "none"
	PermissionRequested PermissionStatus = "requested" // omni asked and the customer has not answered
	PermissionTemporary PermissionStatus = "temporary" // allowed until ExpiresAt (7 days at Meta)
	PermissionPermanent PermissionStatus = "permanent"
	PermissionRejected  PermissionStatus = "rejected"
)

// Permission is the customer's permission to be called from an inbox.
type Permission struct {
	InboxID, ContactID uuid.UUID
	Status             PermissionStatus
	ExpiresAt          *time.Time
	RequestedAt        *time.Time
	RequestedBy        *uuid.UUID
	UpdatedAt          time.Time
}

// AskEvery is how often omni asks a customer for permission (Meta allows one a day, two a
// week).
const AskEvery = 24 * time.Hour

// Allows reports whether the permission lets the business call at t.
func (p Permission) Allows(t time.Time) bool {
	switch p.Status {
	case PermissionPermanent:
		return true
	case PermissionTemporary:
		return p.ExpiresAt == nil || t.Before(*p.ExpiresAt)
	}
	return false
}

// AskedRecently reports whether omni asked for permission less than AskEvery before t.
func (p Permission) AskedRecently(t time.Time) bool {
	return p.RequestedAt != nil && t.Sub(*p.RequestedAt) < AskEvery
}

// Reply is the customer's answer to a permission request.
type Reply struct {
	Accept, Permanent bool
	ExpiresAt         *time.Time
}

// Apply returns the permission after the customer's reply at t.
func (p Permission) Apply(r Reply, t time.Time) Permission {
	p.UpdatedAt = t
	switch {
	case !r.Accept:
		p.Status, p.ExpiresAt = PermissionRejected, nil
	case r.Permanent:
		p.Status, p.ExpiresAt = PermissionPermanent, nil
	default:
		p.Status, p.ExpiresAt = PermissionTemporary, r.ExpiresAt
		if p.ExpiresAt == nil {
			e := t.Add(7 * 24 * time.Hour)
			p.ExpiresAt = &e
		}
	}
	return p
}
