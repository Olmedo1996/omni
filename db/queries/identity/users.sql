-- name: UpsertDevUser :one
-- ONLY for the development user (spec 0001, completed in 0003). Concurrent callers get the
-- same row in a single statement; the user is marked as verified.
-- Do NOT reuse it for real sign-up: it would silently link to an existing account.
INSERT INTO users (id, email, display_name, email_verified_at)
VALUES (@id, @email, @display_name, @now::timestamptz)
ON CONFLICT (email) DO UPDATE SET email_verified_at = coalesce(users.email_verified_at, excluded.email_verified_at)
RETURNING id, email, display_name, email_verified_at, locale, time_zone;

-- name: InsertUserIfAbsent :one
-- Sign-up: returns the new row, or no row (pgx.ErrNoRows) if the email already exists.
INSERT INTO users (id, email, display_name, locale, time_zone, created_at, updated_at)
VALUES (@id, @email, @display_name, @locale, @time_zone, @now::timestamptz, @now::timestamptz)
ON CONFLICT (email) DO NOTHING
RETURNING id, email, display_name, email_verified_at, locale, time_zone;

-- name: GetUserByID :one
SELECT id, email, display_name, email_verified_at, locale, time_zone
FROM users
WHERE id = $1;

-- name: GetUserByEmail :one
SELECT id, email, display_name, email_verified_at, locale, time_zone
FROM users
WHERE email = $1;

-- name: UpdateProfile :one
UPDATE users
SET display_name = @display_name, locale = @locale, time_zone = @time_zone, updated_at = @now::timestamptz
WHERE id = @id
RETURNING id, email, display_name, email_verified_at, locale, time_zone;

-- name: MarkEmailVerified :exec
UPDATE users
SET email_verified_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE id = @id AND email_verified_at IS NULL;

-- name: ListUsersByIDs :many
-- Spec 0004: names and emails of the members of a company.
SELECT id, email, display_name, email_verified_at, locale, time_zone
FROM users
WHERE id = ANY(@ids::uuid[]);

-- name: InsertVerifiedUserIfAbsent :one
-- Spec 0022: a person created by their company's provider, with the email the company
-- owns (verified domain), so confirmed from the start. No row if the email exists.
INSERT INTO users (id, email, display_name, locale, time_zone, email_verified_at, created_at, updated_at)
VALUES (@id, @email, @display_name, @locale, @time_zone, @now::timestamptz, @now::timestamptz, @now::timestamptz)
ON CONFLICT (email) DO NOTHING
RETURNING id, email, display_name, email_verified_at, locale, time_zone;
