package app_test

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// fakeConns is the integrations module as inboxes sees it. It records the order of calls
// and whether the network step ran inside a transaction.
type fakeConns struct {
	conns map[uuid.UUID]*integrations.Connection
	log   *[]string

	prepareErr, verifyErr, connectErr, reconnectErr error
	replaceErr, templatesErr                        error
	verifyInTx, templatesInTx                       bool
	templates                                       integrations.TemplatePage
	connectedProvider                               string
	counted                                         []string

	registers    map[string]bool // providers whose webhook omni registers
	registration integrations.WebhookRegistration
	registerErr  error
	registerInTx bool

	// Spec 0023.
	states     map[uuid.UUID]integrations.HealthState
	health     integrations.HealthView
	checkErr   error
	rotateErr  error
	rotated    integrations.Rotated
	rotateInTx bool
	prevUntil  *time.Time
}

func newFakeConns(log *[]string) *fakeConns {
	return &fakeConns{conns: map[uuid.UUID]*integrations.Connection{}, log: log}
}

func (f *fakeConns) add(connID uuid.UUID, provider, ext string) {
	f.conns[connID] = &integrations.Connection{ID: connID, Provider: provider, ExternalID: ext, Status: integrations.StatusActive,
		Config: map[string]string{"account": ext}, CredentialsSet: true}
}

func (f *fakeConns) rec(s string) { *f.log = append(*f.log, s) }

func (f *fakeConns) Providers() []integrations.ProviderInfo {
	return []integrations.ProviderInfo{{Key: "dev_fake"}}
}

func (f *fakeConns) Prepare(_ context.Context, provider string, _, _ map[string]string) (integrations.Prepared, error) {
	f.rec("prepare")
	f.connectedProvider = provider
	return integrations.Prepared{}, f.prepareErr
}

func (f *fakeConns) Verify(ctx context.Context, p integrations.Prepared) (integrations.Prepared, error) {
	f.rec("verify")
	f.verifyInTx = inTx(ctx)
	if f.verifyErr != nil {
		return integrations.Prepared{}, f.verifyErr
	}
	return p, nil
}

func (f *fakeConns) ConnectTx(_ context.Context, _ integrations.Prepared, _ uuid.UUID) (integrations.Connection, error) {
	f.rec("connect")
	if f.connectErr != nil {
		return integrations.Connection{}, f.connectErr
	}
	c := id.New()
	f.add(c, f.connectedProvider, "acct-"+c.String()[:8])
	return *f.conns[c], nil
}

func (f *fakeConns) ReconnectTx(_ context.Context, cid uuid.UUID, _ integrations.Prepared) (integrations.Connection, error) {
	f.rec("reconnect")
	if f.reconnectErr != nil {
		return integrations.Connection{}, f.reconnectErr
	}
	c, ok := f.conns[cid]
	if !ok {
		return integrations.Connection{}, integrations.ErrNotFound
	}
	c.Status = integrations.StatusActive
	return *c, nil
}

func (f *fakeConns) DisconnectTx(_ context.Context, cid uuid.UUID) error {
	f.rec("disconnect")
	c, ok := f.conns[cid]
	if !ok {
		return integrations.ErrNotFound
	}
	c.Status = integrations.StatusDisconnected
	return nil
}

func (f *fakeConns) Get(_ context.Context, cid uuid.UUID) (integrations.Connection, error) {
	c, ok := f.conns[cid]
	if !ok {
		return integrations.Connection{}, integrations.ErrNotFound
	}
	out := *c
	out.Config, out.ExternalID = nil, "" // what integrations.Get hides
	return out, nil
}

func (f *fakeConns) List(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]integrations.Connection, error) {
	out := map[uuid.UUID]integrations.Connection{}
	for _, i := range ids {
		if c, ok := f.conns[i]; ok {
			out[i] = *c
		}
	}
	return out, nil
}

func (f *fakeConns) Details(_ context.Context, cid uuid.UUID) (integrations.Details, error) {
	c, ok := f.conns[cid]
	if !ok {
		return integrations.Details{}, integrations.ErrNotFound
	}
	d := integrations.Details{Connection: *c}
	if c.Status == integrations.StatusActive {
		d.WebhookURL = "https://app.example.com/webhooks/" + c.Provider + "/TOKEN"
	}
	return d, nil
}

func (f *fakeConns) Record(_ context.Context, provider, action, result string) {
	f.counted = append(f.counted, provider+"/"+action+"/"+result)
}

func (f *fakeConns) PrepareReplacement(_ context.Context, cid uuid.UUID, _ map[string]string) (integrations.Prepared, error) {
	f.rec("prepare_replacement")
	if c, ok := f.conns[cid]; !ok || c.Status != integrations.StatusActive {
		return integrations.Prepared{}, integrations.ErrNotActive
	}
	return integrations.Prepared{}, f.prepareErr
}

func (f *fakeConns) ReplaceCredentialsTx(_ context.Context, cid uuid.UUID, _ integrations.Prepared) (integrations.Connection, error) {
	f.rec("replace")
	if f.replaceErr != nil {
		return integrations.Connection{}, f.replaceErr
	}
	c, ok := f.conns[cid]
	if !ok || c.Status != integrations.StatusActive {
		return integrations.Connection{}, integrations.ErrNotActive
	}
	c.CredentialsState = integrations.CredentialsOK
	c.CredentialsVersion++
	return *c, nil
}

func (f *fakeConns) Templates(ctx context.Context, cid uuid.UUID, _ string) (integrations.TemplatePage, error) {
	f.rec("templates")
	f.templatesInTx = inTx(ctx)
	if _, ok := f.conns[cid]; !ok {
		return integrations.TemplatePage{}, integrations.ErrNotFound
	}
	return f.templates, f.templatesErr
}

// Capabilities says the providers listed in registers register their webhook.
func (f *fakeConns) Capabilities(provider string) integrations.Capabilities {
	return integrations.Capabilities{WebhookRegistration: f.registers[provider]}
}

func (f *fakeConns) RegisterWebhook(ctx context.Context, cid uuid.UUID) (integrations.WebhookRegistration, error) {
	f.rec("register_webhook")
	f.registerInTx = inTx(ctx)
	if f.registerErr != nil {
		return integrations.WebhookRegistration{}, f.registerErr
	}
	c, ok := f.conns[cid]
	if !ok {
		return integrations.WebhookRegistration{}, integrations.ErrNotFound
	}
	if c.Status != integrations.StatusActive {
		return integrations.WebhookRegistration{}, integrations.ErrNotActive
	}
	c.Webhook = f.registration
	if f.registration.Code == integrations.WebhookCredentialsRejected {
		c.CredentialsState = integrations.CredentialsInvalid
	}
	return f.registration, nil
}

func (f *fakeConns) Health(ctx context.Context, cid uuid.UUID) (integrations.HealthView, error) {
	f.rec("health")
	if _, ok := f.conns[cid]; !ok {
		return integrations.HealthView{}, integrations.ErrNotFound
	}
	return f.health, nil
}

func (f *fakeConns) HealthStates(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]integrations.HealthState, error) {
	out := map[uuid.UUID]integrations.HealthState{}
	for _, id := range ids {
		if st, ok := f.states[id]; ok {
			out[id] = st
		}
	}
	return out, nil
}

func (f *fakeConns) RequestCheckTx(_ context.Context, cid uuid.UUID) error {
	f.rec("request_check")
	if f.checkErr != nil {
		return f.checkErr
	}
	c, ok := f.conns[cid]
	if !ok {
		return integrations.ErrNotFound
	}
	if c.Status != integrations.StatusActive {
		return integrations.ErrNotActive
	}
	return nil
}

func (f *fakeConns) RotateWebhookTokenTx(ctx context.Context, cid uuid.UUID) (integrations.Rotated, error) {
	f.rec("rotate")
	f.rotateInTx = inTx(ctx)
	if f.rotateErr != nil {
		return integrations.Rotated{}, f.rotateErr
	}
	c, ok := f.conns[cid]
	if !ok {
		return integrations.Rotated{}, integrations.ErrNotFound
	}
	if c.Status != integrations.StatusActive {
		return integrations.Rotated{}, integrations.ErrNotActive
	}
	r := f.rotated
	r.Connection = *c
	return r, nil
}

func (f *fakeConns) PreviousTokenUntil(context.Context, uuid.UUID) (*time.Time, error) {
	return f.prevUntil, nil
}
