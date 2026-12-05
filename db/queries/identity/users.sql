-- name: UpsertDevUser :one
-- ONLY for the development user (spec 0001). Concurrent callers get the same row in a
-- single statement: the no-op DO UPDATE makes RETURNING yield the existing row.
-- Do NOT reuse it for real sign-up (spec 0003): it would silently link to an existing account.
INSERT INTO users (id, email, display_name)
VALUES ($1, $2, $3)
ON CONFLICT (email) DO UPDATE SET email = users.email
RETURNING id, email, display_name;

-- name: GetUserByID :one
SELECT id, email, display_name
FROM users
WHERE id = $1;
