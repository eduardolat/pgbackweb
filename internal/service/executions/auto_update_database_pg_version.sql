-- name: ExecutionsServiceAutoUpdateDatabasePGVersion :execrows
UPDATE databases AS d
SET pg_version = sqlc.arg('new_version')::TEXT
WHERE d.id = sqlc.arg('database_id')::UUID
  AND d.pg_version = sqlc.arg('old_version')::TEXT
  AND pgp_sym_decrypt(d.connection_string, sqlc.arg('encryption_key')::TEXT)
      = sqlc.arg('connection_string')::TEXT
  AND EXISTS (
    SELECT 1 FROM backups AS b
    WHERE b.id = sqlc.arg('backup_id')::UUID AND b.database_id = d.id
  );
