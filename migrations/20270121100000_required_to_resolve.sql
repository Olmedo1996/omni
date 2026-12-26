-- Spec 0053: an attribute of conversations can be required to resolve, in every inbox or in
-- some (resolve_inbox_ids empty = every inbox).

-- +goose Up
ALTER TABLE attribute_definitions
    ADD COLUMN required_to_resolve boolean NOT NULL DEFAULT false,
    ADD COLUMN resolve_inbox_ids uuid[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT attribute_definitions_required_to_resolve
        CHECK ((NOT required_to_resolve AND cardinality(resolve_inbox_ids) = 0)
               OR (required_to_resolve AND model = 'conversation' AND cardinality(resolve_inbox_ids) <= 50));

-- +goose Down
ALTER TABLE attribute_definitions
    DROP CONSTRAINT attribute_definitions_required_to_resolve,
    DROP COLUMN resolve_inbox_ids,
    DROP COLUMN required_to_resolve;
