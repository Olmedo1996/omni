package app

import (
	"context"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// Page sizes (spec 0007 §7).
const (
	DefaultLimit = 50
	MaxLimit     = 100
)

// The orders of the list.
const (
	SortName   = "name"
	SortRecent = "recent"
)

// ListInput is a request for a page of contacts.
type ListInput struct {
	Q       string
	Blocked *bool
	Deleted bool
	Sort    string
	Cursor  string
	Limit   int
	// Filter is the filter of spec 0038 (created, blocked, channel and custom attributes).
	Filter listfilter.Filter
}

// ContactPage is a page and the cursor of the next one ("" on the last).
type ContactPage struct {
	Items      []domain.Contact
	NextCursor string
}

// List returns a page of contacts. Deleted ones only for whoever has contacts.delete.
func (s *Service) List(ctx context.Context, in ListInput) (ContactPage, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return ContactPage{}, err
	}
	if in.Deleted && !a.CanSeeDeleted {
		return ContactPage{}, httpx.Forbidden()
	}
	if in.Sort == "" {
		in.Sort = SortName
	}
	var bad []domain.FieldError
	if in.Sort != SortName && in.Sort != SortRecent {
		bad = append(bad, domain.FieldError{Field: "sort", Code: "invalid"})
	}
	if in.Limit == 0 {
		in.Limit = DefaultLimit
	}
	if in.Limit < 1 || in.Limit > MaxLimit {
		bad = append(bad, domain.FieldError{Field: "limit", Code: "invalid"})
	}
	search, err := domain.ParseSearch(in.Q)
	if err != nil {
		if ve, ok := err.(*domain.ValidationError); ok { //nolint:errorlint // ParseSearch returns it directly
			bad = append(bad, ve.Fields...)
		} else {
			return ContactPage{}, err
		}
	}
	if len(bad) > 0 {
		return ContactPage{}, &domain.ValidationError{Fields: bad}
	}

	var after *domain.Cursor
	if in.Cursor != "" {
		c, err := domain.DecodeCursor(s.d.CursorSecret, a.TenantID, in.Sort, in.Cursor)
		if err != nil {
			return ContactPage{}, err
		}
		after = &c
	}
	filter := ListFilter{Deleted: in.Deleted, Blocked: in.Blocked, Search: search, After: after, Limit: in.Limit + 1}

	var page ContactPage
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// One row more than asked tells whether there is a next page.
		var rows []NamedContact
		var adv *AdvancedFilter
		if !in.Filter.Empty() {
			adv = &AdvancedFilter{Filter: in.Filter, Now: s.now(), Attributes: map[string]customattrs.Field{}}
			if s.d.Types != nil {
				var err error
				if adv.Attributes, err = s.d.Types.TypesTx(ctx, customattrs.ModelContact); err != nil {
					return err
				}
			}
		}
		switch {
		case in.Sort == SortName && adv != nil:
			var err error
			if rows, err = s.d.Repo.ListByNameFiltered(ctx, filter, adv); err != nil {
				return err
			}
		case in.Sort == SortName:
			var err error
			if rows, err = s.d.Repo.ListByName(ctx, filter); err != nil {
				return err
			}
		default:
			var cs []domain.Contact
			var err error
			if adv != nil {
				cs, err = s.d.Repo.ListByCreatedFiltered(ctx, filter, adv)
			} else {
				cs, err = s.d.Repo.ListByCreated(ctx, filter)
			}
			if err != nil {
				return err
			}
			for _, c := range cs {
				rows = append(rows, NamedContact{Contact: c})
			}
		}
		more := len(rows) > in.Limit
		if more {
			rows = rows[:in.Limit]
		}
		page.Items = make([]domain.Contact, len(rows))
		for i, r := range rows {
			page.Items[i] = r.Contact
		}
		if more {
			last := rows[len(rows)-1]
			cur := domain.Cursor{Sort: in.Sort, ID: last.ID, CreatedAt: last.CreatedAt}
			if in.Sort == SortName {
				cur.NameIsNull, cur.Key, cur.CreatedAt = last.Name == nil, last.SortKey, last.CreatedAt
			}
			page.NextCursor = domain.EncodeCursor(s.d.CursorSecret, a.TenantID, cur)
		}
		return nil
	})
	return page, err
}
