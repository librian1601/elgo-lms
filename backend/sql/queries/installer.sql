-- The web installer checks a database before it migrates it.

-- name: ServerVersion :one
SELECT version() AS version,
       current_setting('server_version_num')::int AS version_num;
