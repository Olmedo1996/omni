package isolation

import (
	"net/http/httptest"
	"sync"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	atjobs "github.com/Olmedo1996/omni/internal/modules/attachments/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/storage/storagetest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// bucketName is the bucket of the world's file storage.
const bucketName = "omni"

var (
	bucketOnce sync.Once
	bucket     *storagetest.S3
	bucketSrv  string
)

// fakeBucket starts, once per test binary, the in-memory bucket every company stores its
// files in, as in production (one bucket, keys prefixed by company).
func fakeBucket() *storagetest.S3 {
	bucketOnce.Do(func() {
		bucket = storagetest.New(bucketName)
		bucketSrv = httptest.NewServer(bucket).URL
	})
	return bucket
}

func bucketURL() string {
	fakeBucket()
	return bucketSrv
}

// attachmentsModule registers the operations and jobs of spec 0029 (files). Its table is
// seeded with an upload of the company's admin, stored in the bucket. The widget's own
// upload and download (/widget/v1) are outside the contract, like the rest of the public
// widget API: their attacks are in the module's integration tests.
func attachmentsModule() Module {
	conv := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	file := Ref(func(c Company) uuid.UUID { return c.AttachmentID })
	return Module{
		Name: "attachments",
		Seed: seedAttachments,
		Operations: []Operation{
			{ID: "getAttachmentSettings", Class: Tenant},
			{ID: "uploadConversationFile", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				Upload: func(c Company) (string, []byte) {
					return c.Mark + " notes.txt", []byte("notes of " + c.Mark + "\n")
				}},
			{ID: "getAttachmentContent", Class: Tenant, PathIDs: map[string]Ref{"id": file}},
		},
		Jobs: []Job{
			{Kind: "attachments.fetch", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return atjobs.FetchArgs{Tenant: argsTenant, Attachment: object.AttachmentID, Connection: object.ConnectionID, AcceptAll: true}
				}},
			// Global: it deletes the objects of deleted files and the uploads never sent, of
			// every company, each company in its own transaction.
			{Kind: "attachments.sweep", Class: SystemJob},
		},
	}
}

// seedAttachments adds a PDF the admin uploaded to the company's conversation and has not
// sent, with its bytes in the bucket. Its name and bytes carry the company's mark, so a
// download of it by another company shows up as a leak.
func seedAttachments(e *testkit.Env, c *Company) {
	c.AttachmentID = id.New()
	body := []byte("%PDF-1.4\n% contract of " + c.Mark + "\n")
	fakeBucket().Put(domain.StorageKey(c.ID, c.AttachmentID), "application/pdf", body)
	e.Exec(`INSERT INTO attachments (id, tenant_id, conversation_id, uploaded_by_type, uploaded_by_id, kind, filename,
		content_type, size_bytes, status)
		VALUES ($1, $2, $3, 'user', $4, 'document', $5, 'application/pdf', $6, 'ready')`,
		c.AttachmentID, c.ID, c.ConversationID, c.AdminID, c.Mark+" contract.pdf", len(body))
}
