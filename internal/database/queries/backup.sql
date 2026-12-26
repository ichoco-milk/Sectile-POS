-- name: GetBackupFolder :one
SELECT * FROM backup_folder;

-- name: SaveBackupFolder :exec
INSERT INTO backup_folder (id, path) VALUES (1, ?)
ON CONFLICT (id) DO UPDATE SET path = excluded.path, last_name = NULL, last_at = NULL, last_position = 0;

-- name: SaveLastBackup :exec
UPDATE backup_folder SET last_name = ?, last_at = ?, last_position = ? WHERE path = ?;

-- name: GetPositionToCopy :one
-- That of the last event. It is 0 while there are no products, since there is nothing to lose.
SELECT CAST(coalesce(max(position), 0) AS INTEGER) FROM events
WHERE EXISTS (SELECT 1 FROM products WHERE is_example = 0);
