package app

import (
	"context"
	"net/url"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// CanShare reports whether the server can give a shared link: a key, a public address and a
// bucket.
func (s *Service) CanShare() bool {
	return len(s.d.SharedKey) > 0 && s.d.PublicURL != "" && s.d.Store != nil
}

// SharedLink is a public address of one file that works for domain.SharedFor (spec 0074), for a
// provider that downloads it while omni sends. domain.ErrNoSharing when the server cannot share.
func (s *Service) SharedLink(tenant, id uuid.UUID) (string, error) {
	if !s.CanShare() {
		return "", domain.ErrNoSharing
	}
	tok := domain.SharedToken(s.d.SharedKey, tenant, id, s.d.Clock.Now().Add(domain.SharedFor))
	return s.d.PublicURL + domain.SharedPath + url.PathEscape(tok), nil
}

// Ready gives a ready attachment without its file, in a transaction of its own, for sending
// it by a shared link. domain.ErrNotReady when it is not ready.
func (s *Service) Ready(ctx context.Context, tenant, id uuid.UUID) (domain.Attachment, error) {
	ctx = ptenancy.WithTenantID(ctx, tenant)
	var a domain.Attachment
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		a, err = s.d.Repo.Get(ctx, tenant, id)
		return err
	})
	if err != nil {
		return domain.Attachment{}, err
	}
	if a.Status != domain.StatusReady {
		return domain.Attachment{}, domain.ErrNotReady
	}
	return a, nil
}

// OpenShared prepares the download of a shared link: only a file of a message that is ready,
// always through omni (never a redirect to the bucket, which a provider may not follow).
// domain.ErrNotFound for any token that does not work, so a caller learns nothing.
func (s *Service) OpenShared(ctx context.Context, token string) (Content, error) {
	if !s.CanShare() {
		return Content{}, domain.ErrNotFound
	}
	tenant, id, err := domain.ParseShared(s.d.SharedKey, token, s.d.Clock.Now())
	if err != nil {
		return Content{}, err
	}
	ctx = ptenancy.WithTenantID(ctx, tenant)
	var a domain.Attachment
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		a, err = s.d.Repo.Get(ctx, tenant, id)
		return err
	})
	if err != nil {
		return Content{}, err
	}
	if a.Status != domain.StatusReady || a.MessageID == nil {
		return Content{}, domain.ErrNotFound
	}
	o, err := s.d.Store.Get(ctx, a.Key(), "")
	if err != nil {
		return Content{}, storageErr(err)
	}
	return Content{Attachment: a, Object: &o, Disposition: a.ContentDisposition()}, nil
}
