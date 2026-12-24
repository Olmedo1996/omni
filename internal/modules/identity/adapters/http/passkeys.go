package http

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Spec 0046: passkeys. The browser's options and answers travel as JSON objects; the
// WebAuthn adapter reads and checks them.

func toPasskey(p domain.Passkey) Passkey {
	return Passkey{Id: p.ID, Name: p.Name, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt, Synced: p.BackupState}
}

func toOptions(o app.PasskeyOptions) (PasskeyOptions, error) {
	var options map[string]any
	if err := json.Unmarshal(o.Options, &options); err != nil {
		return PasskeyOptions{}, err
	}
	return PasskeyOptions{Token: o.Token, Options: options}, nil
}

// answer re-encodes the browser's credential for the adapter.
func answer(credential map[string]any) ([]byte, error) {
	if credential == nil {
		return nil, domain.ErrPasskeyInvalid
	}
	b, err := json.Marshal(credential)
	if err != nil {
		return nil, domain.ErrPasskeyInvalid
	}
	return b, nil
}

// ListPasskeys lists the passkeys of the user.
func (s *Server) ListPasskeys(ctx context.Context, _ ListPasskeysRequestObject) (ListPasskeysResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.uc.ListPasskeys(ctx, a)
	if err != nil {
		return nil, toHTTP(err)
	}
	items := make([]Passkey, len(list))
	for i, p := range list {
		items[i] = toPasskey(p)
	}
	return ListPasskeys200JSONResponse(PasskeyList{Items: items}), nil
}

// StartPasskeyRegistration checks the password and returns the creation options.
func (s *Server) StartPasskeyRegistration(ctx context.Context, req StartPasskeyRegistrationRequestObject) (StartPasskeyRegistrationResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	o, err := s.uc.StartPasskeyRegistration(ctx, a, req.Body.Password)
	if err != nil {
		return nil, toHTTP(err)
	}
	out, err := toOptions(o)
	if err != nil {
		return nil, toHTTP(err)
	}
	return StartPasskeyRegistration200JSONResponse(out), nil
}

// AddPasskey stores the credential the browser created.
func (s *Server) AddPasskey(ctx context.Context, req AddPasskeyRequestObject) (AddPasskeyResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	response, err := answer(req.Body.Credential)
	if err != nil {
		return nil, toHTTP(err)
	}
	p, err := s.uc.AddPasskey(ctx, a, req.Body.Token, response, deref(req.Body.Name))
	if err != nil {
		return nil, toHTTP(err)
	}
	return AddPasskey201JSONResponse(toPasskey(p)), nil
}

// RenamePasskey changes the name of a passkey of the user.
func (s *Server) RenamePasskey(ctx context.Context, req RenamePasskeyRequestObject) (RenamePasskeyResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	p, err := s.uc.RenamePasskey(ctx, a, req.Id, req.Body.Name)
	if err != nil {
		return nil, toHTTP(err)
	}
	return RenamePasskey200JSONResponse(toPasskey(p)), nil
}

// RemovePasskey deletes a passkey of the user after the password.
func (s *Server) RemovePasskey(ctx context.Context, req RemovePasskeyRequestObject) (RemovePasskeyResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.RemovePasskey(ctx, a, req.Id, req.Body.Password); err != nil {
		return nil, toHTTP(err)
	}
	return RemovePasskey204Response{}, nil
}

// StartPasskeyLogin returns the request options of a passkey sign-in or second step.
func (s *Server) StartPasskeyLogin(ctx context.Context, req StartPasskeyLoginRequestObject) (StartPasskeyLoginResponseObject, error) {
	o, err := s.uc.StartPasskeyLogin(ctx, deref(req.Body.Challenge), info(ctx).client)
	if err != nil {
		return nil, toHTTP(err)
	}
	out, err := toOptions(o)
	if err != nil {
		return nil, toHTTP(err)
	}
	return StartPasskeyLogin200JSONResponse(out), nil
}

// LoginPasskey opens a session with a passkey and sets its cookies.
func (s *Server) LoginPasskey(ctx context.Context, req LoginPasskeyRequestObject) (LoginPasskeyResponseObject, error) {
	response, err := answer(req.Body.Credential)
	if err != nil {
		return nil, toHTTP(err)
	}
	res, err := s.uc.LoginPasskey(ctx, req.Body.Token, response, info(ctx).client)
	if err != nil {
		return nil, toHTTP(err)
	}
	return loginPasskeyOK{loginOK{me: toMe(res.User), cookies: s.cookies, token: res.Token, session: res.SessionID}}, nil
}

// loginPasskeyOK sets the session cookies like a login.
type loginPasskeyOK struct{ loginOK }

func (r loginPasskeyOK) VisitLoginPasskeyResponse(w http.ResponseWriter) error {
	return r.VisitLoginResponse(w)
}
