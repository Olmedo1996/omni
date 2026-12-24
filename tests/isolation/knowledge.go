package isolation

import (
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
	file := func(c Company) (string, []byte) {
		return c.Mark + ".pdf", pdftest.Build(c.Mark + " politica de cambios")
	}
	return Module{
		Name: "knowledge",
		Seed: seedKnowledge,
		Operations: []Operation{
			{ID: "listKnowledgeSources", Class: Tenant, Plain: map[string]string{"kind": "", "status": "", "q": ""}},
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
			// Global: the sweep lists the companies with pieces, then queues a job in each one.
			{Kind: "knowledge.sweep", Class: SystemJob},
		},
	}
}

// seedKnowledge adds a published article and a page that was fetched, each with one piece, and
// a PDF kept as a draft.
func seedKnowledge(e *testkit.Env, c *Company) {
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
