-- name: GetReceiptDesign :one
SELECT design FROM receipt_design;

-- name: SaveReceiptDesign :exec
UPDATE receipt_design SET design = ?;

-- name: ListReceiptImages :many
SELECT * FROM receipt_images WHERE id IN (SELECT value FROM json_each(sqlc.arg(ids)));

-- name: ListReceiptImageIDs :many
SELECT id FROM receipt_images ORDER BY id;

-- name: CreateReceiptImage :exec
INSERT INTO receipt_images (id, content) VALUES (?, ?) ON CONFLICT DO NOTHING;
