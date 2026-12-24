-- Spec 0041 (part 3): PDF files as sources of the knowledge base (ADR-0049). Only the text
-- taken from the file is kept, as the body of the source, with the file's name; the file is not
-- stored. A PDF is a draft or published, like an article.

-- +goose Up
ALTER TABLE knowledge_sources DROP CONSTRAINT knowledge_sources_kind_check;
ALTER TABLE knowledge_sources ADD CONSTRAINT knowledge_sources_kind_check
    CHECK (kind IN ('article', 'faq', 'page', 'pdf'));
ALTER TABLE knowledge_sources ADD COLUMN file_name text NOT NULL DEFAULT ''
    CHECK (char_length(file_name) <= 255);
ALTER TABLE knowledge_sources ADD CONSTRAINT knowledge_sources_pdf_file CHECK ((kind = 'pdf') = (file_name <> ''));

-- +goose Down
DELETE FROM knowledge_sources WHERE kind = 'pdf';
ALTER TABLE knowledge_sources DROP CONSTRAINT knowledge_sources_pdf_file;
ALTER TABLE knowledge_sources DROP COLUMN file_name;
ALTER TABLE knowledge_sources DROP CONSTRAINT knowledge_sources_kind_check;
ALTER TABLE knowledge_sources ADD CONSTRAINT knowledge_sources_kind_check
    CHECK (kind IN ('article', 'faq', 'page'));
