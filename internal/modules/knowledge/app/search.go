package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Search sizes.
const (
	searchEach    = 20
	searchResults = 10
	searchPer     = 3
	retrieveMax   = 8
	retrievePer   = 2
)

// Search finds what is live in the base for a person, by words and, when the company chose an
// embedding model, by meaning.
func (s *Service) Search(ctx context.Context, query string) ([]domain.Match, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return nil, err
	}
	query = trimQuery(query)
	if query == "" {
		return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "q", Code: "required"}}}
	}
	return s.find(ptenancy.WithTenantID(ctx, a.TenantID), query, "search:"+a.UserID.String()+":"+s.d.IDs.New().String(), searchResults, searchPer)
}

// Retrieve finds the chunks the AI reads for a text (the customer's last message, a question
// to the copilot), with the company of ctx and no permission check: the caller checked access
// to the conversation. It runs outside any transaction. key makes a retry count once.
func (s *Service) Retrieve(ctx context.Context, text, key string) ([]domain.Match, error) {
	text = trimQuery(text)
	if text == "" {
		return nil, nil
	}
	found, err := s.find(ctx, text, "retrieve:"+key, retrieveMax, retrievePer)
	if err != nil {
		return nil, err
	}
	return domain.Context(found), nil
}

// find mixes the search by words with the search by meaning. The query's embedding is made
// outside any transaction; when the AI cannot make it, only the words count.
func (s *Service) find(ctx context.Context, query, key string, limit, per int) ([]domain.Match, error) {
	var text []domain.Match
	var model uuid.UUID
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if text, err = s.d.Repo.TextSearch(ctx, query, searchEach); err != nil {
			return err
		}
		model, err = s.currentModel(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	var semantic []domain.Match
	if model != uuid.Nil {
		vectors, got, reason, err := s.d.Embedder.Embed(ctx, key, []string{query})
		if err != nil {
			return nil, err
		}
		if reason == "" && got == model && len(vectors) == 1 {
			if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
				var err error
				semantic, err = s.d.Repo.VectorSearch(ctx, model, vectors[0], searchEach)
				return err
			}); err != nil {
				return nil, err
			}
		}
	}
	searches.Add(ctx, 1, semanticAttr(len(semantic) > 0))
	return domain.Mix(semantic, text, limit, per), nil
}
