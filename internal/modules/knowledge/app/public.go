package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Sizes of the public pages.
const (
	homePerCategory = 6
	popularCount    = 5
	relatedCount    = 5
	popularDays     = 30
)

// Visitor is who reads a page of the help center, as the request tells it.
type Visitor struct{ IP, UserAgent string }

// Center is the help center a public page belongs to.
type Center struct {
	TenantID uuid.UUID
	Settings domain.HelpCenter
	Locale   string
	// WidgetKey opens the web chat of «Escribinos»; empty: no button.
	WidgetKey string
}

// MovedError says the address is an old one: the page lives at Slug (the center) and Article
// (the article, when the page is one).
type MovedError struct{ Slug, Article string }

func (e *MovedError) Error() string { return "knowledge: moved" }

// PublicCategory is a category of the home page with its first articles.
type PublicCategory struct {
	Category domain.Category
	Items    []PublicItem
	Count    int
}

// HomePage is the start of a help center.
type HomePage struct {
	Center     Center
	Categories []PublicCategory
	// Loose are the articles without a category.
	Loose   []PublicItem
	Popular []PublicItem
}

// CategoryPage is a category with all its articles.
type CategoryPage struct {
	Center   Center
	Category domain.Category
	Items    []PublicItem
}

// ArticlePage is an article with its category and the others of the category.
type ArticlePage struct {
	Center   Center
	Article  PublicArticle
	Category *domain.Category
	Related  []PublicItem
	// VoteToken protects the «¿Te sirvió?» form of this reader.
	VoteToken string
}

// SearchResult is an article a search found, with the passage that matched.
type SearchResult struct {
	Item    PublicItem
	Snippet string
}

// SearchPage is a search of the help center.
type SearchPage struct {
	Center  Center
	Query   string
	Results []SearchResult
	// Semantic says the meaning counted (an embedding model answered).
	Semantic bool
}

// SitemapPage lists every public address of a help center.
type SitemapPage struct {
	Center     Center
	Categories []domain.Category
	Items      []PublicItem
}

// open finds the help center of an address and runs fn in its company. An old address answers
// MovedError; an address of no center, or of one turned off, domain.ErrNotFound.
func (s *Service) open(ctx context.Context, slug string, fn func(ctx context.Context, c Center) error) (context.Context, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" || len(slug) > 40 {
		return ctx, domain.ErrNotFound
	}
	now := s.now()
	var tenant uuid.UUID
	var current string
	if err := s.d.Tx.WithoutTenant(ctx, "knowledge: resolve a help center address", func(ctx context.Context) error {
		var err error
		tenant, current, err = s.d.Repo.ResolveAddress(ctx, slug, now)
		return err
	}); err != nil {
		return ctx, err
	}
	if current == "" {
		return ctx, domain.ErrNotFound
	}
	if current != slug {
		return ctx, &MovedError{Slug: current}
	}
	ctx = ptenancy.WithTenantID(ctx, tenant)
	var c Center
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		h, err := s.d.Repo.HelpCenter(ctx)
		if err != nil {
			return err
		}
		if !h.Enabled || h.Slug != slug {
			return domain.ErrNotFound
		}
		_, locale, err := s.d.Repo.TenantInfo(ctx)
		if err != nil {
			return err
		}
		c = Center{TenantID: tenant, Settings: h, Locale: locale}
		return nil
	})
	if err != nil {
		return ctx, err
	}
	if c.Settings.ChatInboxID != nil && s.d.Widgets != nil {
		key, err := s.d.Widgets.WidgetKey(ctx, *c.Settings.ChatInboxID)
		switch {
		case err == nil:
			c.WidgetKey = key
		case !errors.Is(err, domain.ErrNotFound):
			return ctx, err
		}
	}
	return ctx, s.d.Tx.WithTenant(ctx, func(ctx context.Context) error { return fn(ctx, c) })
}

// Home is the start page: the categories with their first articles and the most read.
func (s *Service) Home(ctx context.Context, slug string) (HomePage, error) {
	var out HomePage
	_, err := s.open(ctx, slug, func(ctx context.Context, c Center) error {
		out.Center = c
		cats, err := s.d.Repo.Categories(ctx)
		if err != nil {
			return err
		}
		items, err := s.d.Repo.PublicSources(ctx, nil)
		if err != nil {
			return err
		}
		byCat := map[uuid.UUID][]PublicItem{}
		for _, it := range items {
			if it.CategoryID == nil {
				out.Loose = append(out.Loose, it)
				continue
			}
			byCat[*it.CategoryID] = append(byCat[*it.CategoryID], it)
		}
		for _, cat := range cats {
			list := byCat[cat.ID]
			if len(list) == 0 {
				continue
			}
			pc := PublicCategory{Category: cat, Count: len(list), Items: list}
			if len(list) > homePerCategory {
				pc.Items = list[:homePerCategory]
			}
			out.Categories = append(out.Categories, pc)
		}
		out.Popular, err = s.d.Repo.MostViewed(ctx, day(s.now()).AddDate(0, 0, -popularDays), popularCount)
		return err
	})
	return out, err
}

// Category is a category page.
func (s *Service) Category(ctx context.Context, slug, category string) (CategoryPage, error) {
	var out CategoryPage
	_, err := s.open(ctx, slug, func(ctx context.Context, c Center) error {
		out.Center = c
		cat, err := s.d.Repo.CategoryBySlug(ctx, category)
		if err != nil {
			return err
		}
		out.Category = cat
		out.Items, err = s.d.Repo.PublicSources(ctx, &cat.ID)
		if err == nil && len(out.Items) == 0 {
			return domain.ErrNotFound // a category with nothing public is not a page
		}
		return err
	})
	return out, err
}

// Article is an article page; a reader's first read of the day counts one view. An article
// found by its old address answers MovedError.
func (s *Service) Article(ctx context.Context, slug, article string, v Visitor) (ArticlePage, error) {
	var out ArticlePage
	_, err := s.open(ctx, slug, func(ctx context.Context, c Center) error {
		out.Center = c
		a, err := s.d.Repo.PublicSource(ctx, article)
		if err != nil {
			return err
		}
		if !a.Current {
			return &MovedError{Slug: c.Settings.Slug, Article: a.Slug}
		}
		out.Article = a
		if a.CategoryID != nil {
			cats, err := s.d.Repo.Categories(ctx)
			if err != nil {
				return err
			}
			for i := range cats {
				if cats[i].ID == *a.CategoryID {
					out.Category = &cats[i]
				}
			}
			same, err := s.d.Repo.PublicSources(ctx, a.CategoryID)
			if err != nil {
				return err
			}
			for _, it := range same {
				if it.ID != a.ID && len(out.Related) < relatedCount {
					out.Related = append(out.Related, it)
				}
			}
		}
		now := s.now()
		reader := domain.Reader(s.d.ReaderKey, now, v.IP, v.UserAgent)
		out.VoteToken = voteToken(s.d.ReaderKey, day(now), reader, a.ID)
		if domain.IsBot(v.UserAgent) {
			return nil
		}
		if err := s.d.Repo.RecordView(ctx, a.ID, day(now), reader); err != nil {
			return err
		}
		pageViews.Add(ctx, 1, pageAttr("article"))
		return nil
	})
	return out, err
}

// Vote stores a reader's «¿Te sirvió?» of the day; voting again changes it. The token is the
// one the reader's page carried, today's or yesterday's (a page open across midnight).
func (s *Service) Vote(ctx context.Context, slug, article string, vote domain.Vote, token string, v Visitor) (string, error) {
	var current string
	_, err := s.open(ctx, slug, func(ctx context.Context, _ Center) error {
		a, err := s.d.Repo.PublicSource(ctx, article)
		if err != nil {
			return err
		}
		current = a.Slug
		now := s.now()
		today := day(now)
		reader := domain.Reader(s.d.ReaderKey, now, v.IP, v.UserAgent)
		yesterday := today.AddDate(0, 0, -1)
		ok := hmac.Equal([]byte(token), []byte(voteToken(s.d.ReaderKey, today, reader, a.ID))) ||
			hmac.Equal([]byte(token), []byte(voteToken(s.d.ReaderKey, yesterday, domain.Reader(s.d.ReaderKey, yesterday, v.IP, v.UserAgent), a.ID)))
		if !ok {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "token", Code: "invalid"}}}
		}
		if domain.IsBot(v.UserAgent) {
			return nil
		}
		if err := s.d.Repo.RecordVote(ctx, a.ID, today, reader, vote); err != nil {
			return err
		}
		votes.Add(ctx, 1, voteAttr(vote))
		return nil
	})
	return current, err
}

// voteToken binds a vote form to its reader, day and article, so another site cannot post
// votes on a visitor's behalf and a form is not reused on another article.
func voteToken(key []byte, d time.Time, reader []byte, article uuid.UUID) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("omni.help.vote\x00"))
	m.Write([]byte(d.Format(time.DateOnly)))
	m.Write(reader)
	m.Write(article[:])
	return hex.EncodeToString(m.Sum(nil)[:16])
}

// PublicSearch finds public articles by words and, when the company chose an embedding model, by
// meaning. Without the model, with the budget spent or with the provider down it searches by
// words and says nothing.
func (s *Service) PublicSearch(ctx context.Context, slug, query string) (SearchPage, error) {
	query = strings.Join(strings.Fields(query), " ")
	if r := []rune(query); len(r) > domain.MaxPublicQuery {
		query = string(r[:domain.MaxPublicQuery])
	}
	var out SearchPage
	var text []domain.Match
	var model uuid.UUID
	var items map[uuid.UUID]PublicItem
	ctx, err := s.open(ctx, slug, func(ctx context.Context, c Center) error {
		out.Center, out.Query = c, query
		if query == "" {
			return nil
		}
		var err error
		if text, err = s.d.Repo.PublicTextSearch(ctx, query, searchEach); err != nil {
			return err
		}
		if model, err = s.currentModel(ctx); err != nil {
			return err
		}
		list, err := s.d.Repo.PublicSources(ctx, nil)
		items = make(map[uuid.UUID]PublicItem, len(list))
		for _, it := range list {
			items[it.ID] = it
		}
		return err
	})
	if err != nil || query == "" {
		return out, err
	}
	var semantic []domain.Match
	if model != uuid.Nil && utf8.RuneCountInString(query) >= 3 {
		vectors, got, reason, err := s.d.Embedder.Embed(ctx, "help:"+s.d.IDs.New().String(), []string{query})
		if err == nil && reason == "" && got == model && len(vectors) == 1 {
			err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
				var err error
				semantic, err = s.d.Repo.PublicVectorSearch(ctx, model, vectors[0], searchEach)
				return err
			})
		}
		if err != nil {
			// The words still answer; the page never shows the provider's trouble.
			s.d.Logger.WarnContext(ctx, "help center search by meaning failed", "error", err)
			semantic = nil
		}
	}
	out.Semantic = len(semantic) > 0
	mode := "text"
	if out.Semantic {
		mode = "semantic"
	}
	helpSearches.Add(ctx, 1, modeAttr(mode))
	for _, m := range domain.Mix(semantic, text, domain.PublicSearchSize, 1) {
		it, ok := items[m.SourceID]
		if !ok {
			continue
		}
		out.Results = append(out.Results, SearchResult{Item: it, Snippet: snippet(m.Content, m.Title)})
	}
	return out, nil
}

// snippet is the passage of a match without the title the chunk starts with, cut at a word.
func snippet(content, title string) string {
	c := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(content), title))
	c = strings.Join(strings.Fields(c), " ")
	const maxLen = 240
	if r := []rune(c); len(r) > maxLen {
		c = string(r[:maxLen])
		if i := strings.LastIndexByte(c, ' '); i > maxLen/2 {
			c = c[:i]
		}
		c += "…"
	}
	return c
}

// Sitemap lists the public addresses of a help center.
func (s *Service) Sitemap(ctx context.Context, slug string) (SitemapPage, error) {
	var out SitemapPage
	_, err := s.open(ctx, slug, func(ctx context.Context, c Center) error {
		out.Center = c
		var err error
		if out.Items, err = s.d.Repo.PublicSources(ctx, nil); err != nil {
			return err
		}
		cats, err := s.d.Repo.Categories(ctx)
		if err != nil {
			return err
		}
		used := map[uuid.UUID]bool{}
		for _, it := range out.Items {
			if it.CategoryID != nil {
				used[*it.CategoryID] = true
			}
		}
		for _, cat := range cats {
			if used[cat.ID] {
				out.Categories = append(out.Categories, cat)
			}
		}
		sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].UpdatedAt.After(out.Items[j].UpdatedAt) })
		return nil
	})
	return out, err
}

// PublicLogo is the logo of a help center.
func (s *Service) PublicLogo(ctx context.Context, slug string) (data []byte, contentType string, at time.Time, err error) {
	_, err = s.open(ctx, slug, func(ctx context.Context, _ Center) error {
		var err error
		data, contentType, at, err = s.d.Repo.Logo(ctx)
		return err
	})
	return data, contentType, at, err
}
