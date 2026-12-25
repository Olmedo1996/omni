package isolation

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	kjobs "github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/pdf/pdftest"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// knowledgeModule registers the operations, jobs and tables of spec 0041 (the knowledge base).
func knowledgeModule() Module {
	source := Ref(func(c Company) uuid.UUID { return c.KnowledgeSourceID })
	page := Ref(func(c Company) uuid.UUID { return c.KnowledgePageID })
	pdf := Ref(func(c Company) uuid.UUID { return c.KnowledgePDFID })
	category := Ref(func(c Company) uuid.UUID { return c.KnowledgeCategoryID })
	empty := Rejection{Status: http.StatusOK}
	png := func(c Company) (string, []byte) { return c.Mark + ".png", []byte("\x89PNG\r\n\x1a\n" + c.Mark) }
	file := func(c Company) (string, []byte) {
		return c.Mark + ".pdf", pdftest.Build(c.Mark + " politica de cambios")
	}
	return Module{
		Name: "knowledge",
		Seed: seedKnowledge,
		Operations: []Operation{
			// A category of another company filters like one without articles: an empty list.
			{ID: "listKnowledgeSources", Class: Tenant, Plain: map[string]string{"kind": "", "status": "", "q": "", "public": "true"},
				PathIDs: map[string]Ref{"category_id": category}, Rejections: map[string]Rejection{"category_id": empty}},
			{ID: "createKnowledgeSource", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"kind": "faq", "title": c.Mark + " ¿pregunta?", "body": "respuesta", "publish": true}
			}},
			{ID: "getKnowledgeSource", Class: Tenant, PathIDs: map[string]Ref{"id": source}},
			{ID: "updateKnowledgeSource", Class: Tenant, PathIDs: map[string]Ref{"id": source}, Body: func(c Company) map[string]any {
				return map[string]any{"title": c.Mark + " renamed", "version": 1}
			}},
			{ID: "deleteKnowledgeSource", Class: Tenant, PathIDs: map[string]Ref{"id": source}},
			{ID: "refreshKnowledgeSource", Class: Tenant, PathIDs: map[string]Ref{"id": page}},
			{ID: "searchKnowledge", Class: Tenant, Plain: map[string]string{"q": "envios"}},
			{ID: "uploadKnowledgePDF", Class: Tenant, Upload: file, Body: func(Company) map[string]any {
				return map[string]any{"publish": "true"}
			}},
			// The help center of spec 0049: its settings, logo, categories and the numbers of an article.
			{ID: "getHelpCenter", Class: Tenant},
			// The «Escribinos» inbox must be a web chat of the company: one of B is not one.
			{ID: "saveHelpCenter", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"enabled": true, "slug": c.HelpSlug, "name": c.Mark + " ayuda", "version": 1}
			}, BodyIDs: map[string]Ref{"chat_inbox_id": Ref(func(c Company) uuid.UUID { return c.WebchatInboxID })},
				Rejections: map[string]Rejection{"chat_inbox_id": {Status: http.StatusUnprocessableEntity, Code: "validation_failed"}}},
			{ID: "uploadHelpCenterLogo", Class: Tenant, Upload: png},
			{ID: "deleteHelpCenterLogo", Class: Tenant},
			{ID: "listKnowledgeCategories", Class: Tenant},
			{ID: "createKnowledgeCategory", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " nueva"}
			}},
			// The order must name every category of the company once: one of B is not one of them.
			{ID: "orderKnowledgeCategories", Class: Tenant, BodyIDs: map[string]Ref{"ids[]": category},
				Body:       func(c Company) map[string]any { return map[string]any{"ids": []any{c.KnowledgeCategoryID.String()}} },
				Rejections: map[string]Rejection{"ids[]": {Status: http.StatusUnprocessableEntity, Code: "validation_failed"}}},
			{ID: "updateKnowledgeCategory", Class: Tenant, PathIDs: map[string]Ref{"id": category}, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " renombrada", "version": 1}
			}},
			{ID: "deleteKnowledgeCategory", Class: Tenant, PathIDs: map[string]Ref{"id": category}},
			{ID: "getKnowledgeSourceStats", Class: Tenant, PathIDs: map[string]Ref{"id": source}},
			{ID: "replaceKnowledgePDF", Class: Tenant, PathIDs: map[string]Ref{"id": pdf}, Upload: file, Body: func(Company) map[string]any {
				return map[string]any{"version": "1"}
			}},
		},
		Jobs: []Job{
			{Kind: "knowledge.index", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return kjobs.IndexArgs{Tenant: argsTenant, Source: object.KnowledgeSourceID, Version: 1}
			}},
			{Kind: "knowledge.fetch", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return kjobs.FetchArgs{Tenant: argsTenant, Source: object.KnowledgePageID, Version: 1}
			}},
			{Kind: "knowledge.embed", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, _ Company) river.JobArgs {
				return kjobs.EmbedArgs{Tenant: argsTenant}
			}},
			// Global: the sweep lists the companies, then queues a job in each one with pieces.
			{Kind: "knowledge.sweep", Class: SystemJob},
			// Global: it drops old help center addresses, then purges old stats inside each company.
			{Kind: "knowledge.purge_help", Class: SystemJob},
		},
	}
}

// seedKnowledge adds a published article and a page that was fetched, each with one piece, and
// a PDF kept as a draft; the article is public in a category of the company's help center,
// with a reader's view and vote of today (spec 0049).
func seedKnowledge(e *testkit.Env, c *Company) {
	defer seedHelpCenter(e, c)
	c.KnowledgeSourceID, c.KnowledgePageID, c.KnowledgePDFID = id.New(), id.New(), id.New()
	e.Exec(`INSERT INTO knowledge_sources (id, tenant_id, kind, title, body, file_name, status, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, 'pdf', $3, 'Cambios en 15 días.', $4, 'draft', $5, $5, now(), now())`, c.KnowledgePDFID, c.ID, c.Mark+" cambios", c.Mark+".pdf", c.AdminID)
	e.Exec(`INSERT INTO knowledge_sources (id, tenant_id, kind, title, body, status, created_by, updated_by, created_at, updated_at)
		VALUES ($1, $2, 'article', $3, 'Enviamos en 48 horas.', 'published', $4, $4, now(), now())`, c.KnowledgeSourceID, c.ID, c.Mark+" envios", c.AdminID)
	e.Exec(`INSERT INTO knowledge_sources (id, tenant_id, kind, title, body, url, status, fetched_at, created_at, updated_at)
		VALUES ($1, $2, 'page', $3, 'Devoluciones en 30 días.', $4, 'ready', now(), now(), now())`,
		c.KnowledgePageID, c.ID, c.Mark+" devoluciones", "https://example.com/"+c.Mark)
	for _, s := range []struct {
		source uuid.UUID
		text   string
	}{{c.KnowledgeSourceID, c.Mark + " envios\n\nEnviamos en 48 horas."}, {c.KnowledgePageID, c.Mark + " devoluciones\n\nDevoluciones en 30 días."}} {
		e.Exec(`INSERT INTO knowledge_chunks (id, tenant_id, source_id, source_version, position, content, content_hash)
			VALUES ($1, $2, $3, 1, 0, $4, $5)`, id.New(), c.ID, s.source, s.text, domain.Hash(s.text))
	}
}

func seedHelpCenter(e *testkit.Env, c *Company) {
	c.KnowledgeCategoryID = id.New()
	c.HelpSlug = c.Mark + "-" + strings.ReplaceAll(c.ID.String(), "-", "")[24:]
	e.Exec(`INSERT INTO help_centers (tenant_id, enabled, slug, name, version, updated_at) VALUES ($1, true, $2, $3, 1, now())`,
		c.ID, c.HelpSlug, c.Mark+" ayuda")
	e.Exec(`INSERT INTO help_center_addresses (slug, route_tenant_id) VALUES ($1, $2)`, c.HelpSlug, c.ID)
	e.Exec(`INSERT INTO knowledge_categories (id, tenant_id, name, slug, description, position, version, created_at, updated_at)
		VALUES ($1, $2, $3, 'envios', $4, 0, 1, now(), now())`, c.KnowledgeCategoryID, c.ID, c.Mark+" envios", c.Mark+" descripcion")
	e.Exec(`UPDATE knowledge_sources SET public = true, category_id = $1, slug = 'envios' WHERE tenant_id = $2 AND id = $3`,
		c.KnowledgeCategoryID, c.ID, c.KnowledgeSourceID)
	e.Exec(`INSERT INTO knowledge_daily_stats (tenant_id, source_id, day, reader, viewed, vote)
		VALUES ($1, $2, current_date, $3, true, 1)`, c.ID, c.KnowledgeSourceID, []byte(c.Mark + "-reader-16b")[:16])
}
