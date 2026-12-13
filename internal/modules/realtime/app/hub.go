// Package app holds the hub of the realtime gateway (spec 0013): which connected person
// receives which event. It owns no domain state.
package app

import (
	"errors"
	"sync"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/realtime/domain"
)

// MaxConnectionsPerUser bounds the sockets one person can hold open (tabs and devices).
const MaxConnectionsPerUser = 8

// SendBuffer is how many frames a slow client may fall behind before it is dropped.
const SendBuffer = 64

// ErrTooManyConnections means the person is at MaxConnectionsPerUser.
var ErrTooManyConnections = errors.New("realtime: too many connections")

// Client is one open socket of a person in a company.
type Client struct {
	Tenant, User uuid.UUID
	Send         chan []byte
	// Kick closes the socket (the hub never blocks on a client).
	Kick func(reason string)

	mu      sync.RWMutex
	admin   bool
	inboxes map[uuid.UUID]struct{}
}

// NewClient returns a client with the access it had when it connected.
func NewClient(tenant, user uuid.UUID, admin bool, inboxes []uuid.UUID, kick func(string)) *Client {
	c := &Client{Tenant: tenant, User: user, Send: make(chan []byte, SendBuffer), Kick: kick}
	c.SetAccess(admin, inboxes)
	return c
}

// SetAccess replaces what the client may see (membership changes while it is connected).
func (c *Client) SetAccess(admin bool, inboxes []uuid.UUID) {
	set := make(map[uuid.UUID]struct{}, len(inboxes))
	for _, id := range inboxes {
		set[id] = struct{}{}
	}
	c.mu.Lock()
	c.admin, c.inboxes = admin, set
	c.mu.Unlock()
}

func (c *Client) sees(e domain.Event) bool {
	if c.Tenant != e.TenantID {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.admin {
		return true
	}
	_, ok := c.inboxes[e.InboxID]
	return ok
}

// Hub routes events to the clients of this process.
type Hub struct {
	mu      sync.Mutex
	clients map[*Client]struct{}
	perUser map[uuid.UUID]int
}

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{clients: map[*Client]struct{}{}, perUser: map[uuid.UUID]int{}}
}

// Register adds a client, or fails when the person has too many sockets.
func (h *Hub) Register(c *Client) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.perUser[c.User] >= MaxConnectionsPerUser {
		return ErrTooManyConnections
	}
	h.perUser[c.User]++
	h.clients[c] = struct{}{}
	return nil
}

// Unregister removes a client. Safe to call twice.
func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	if h.perUser[c.User]--; h.perUser[c.User] <= 0 {
		delete(h.perUser, c.User)
	}
}

// Clients returns a snapshot of the connected clients.
func (h *Hub) Clients() []*Client {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		out = append(out, c)
	}
	return out
}

// Dispatch sends e to every client that may see it. It never blocks: a client whose
// buffer is full is kicked and will resync when it reconnects.
func (h *Hub) Dispatch(e domain.Event) {
	frame := e.ClientJSON()
	for _, c := range h.Clients() {
		if c.sees(e) {
			h.send(c, frame)
		}
	}
}

// Resync tells every client that events may have been missed (the bus reconnected).
func (h *Hub) Resync() {
	frame := domain.Event{Type: domain.Resync}.ClientJSON()
	for _, c := range h.Clients() {
		h.send(c, frame)
	}
}

func (h *Hub) send(c *Client, frame []byte) {
	select {
	case c.Send <- frame:
	default:
		c.Kick("slow consumer")
	}
}
