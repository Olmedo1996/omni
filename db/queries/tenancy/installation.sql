-- installation is global and has one row.

-- name: GetInstallation :one
SELECT setup_completed_at FROM installation WHERE id;

-- name: CompleteSetup :execrows
-- /setup: 0 rows means the installation is already configured (setup_done). Concurrent
-- callers wait for the first one's row lock and then see it done.
UPDATE installation SET setup_completed_at = @now::timestamptz
WHERE id AND setup_completed_at IS NULL;

-- name: MarkSetupDone :exec
-- Any other first company (sign-up, CLI, development). Once done, the WHERE matches no
-- row, so later creations neither write nor lock it.
UPDATE installation SET setup_completed_at = @now::timestamptz
WHERE id AND setup_completed_at IS NULL;
