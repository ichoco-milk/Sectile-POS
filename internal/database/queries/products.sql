-- name: CountProducts :one
SELECT count(*) FROM products
WHERE (deleted_at IS NOT NULL) = +CAST(sqlc.arg(is_deleted) AS BOOLEAN)
  AND (barcode = sqlc.arg(barcode)
       OR NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(words) AS TEXT)) AS word WHERE instr(search_name, word.value) = 0));

-- name: ListProductIDs :many
-- Those that exist, without the examples.
SELECT id FROM products WHERE deleted_at IS NULL AND is_example = 0;

-- name: ListAllProducts :many
-- Also the deleted ones, but not the examples, which are only in this PC.
SELECT * FROM products WHERE is_example = 0 ORDER BY id;

-- name: ListProductsAfter :many
-- The next ones of those that exist, also the examples, by name.
SELECT * FROM products
WHERE deleted_at IS NULL AND (search_name, id) > (sqlc.arg(after_name), sqlc.arg(after_id))
ORDER BY search_name, id
LIMIT sqlc.arg(batch_size);

-- name: CountCurrentProducts :one
-- Those of ListProductsAfter.
SELECT count(*) FROM products WHERE deleted_at IS NULL;

-- name: ListProducts :many
-- The newest first or, of the deleted ones, the last to be deleted. Without the + before the
-- CAST, SQLite would not use the index products_by_date and would sort them all.
SELECT * FROM products
WHERE (deleted_at IS NOT NULL) = +CAST(sqlc.arg(is_deleted) AS BOOLEAN)
  AND (barcode = sqlc.arg(barcode)
       OR NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(words) AS TEXT)) AS word WHERE instr(search_name, word.value) = 0))
ORDER BY coalesce(deleted_at, created_at) DESC, id DESC
LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(skip);

-- name: GetProduct :one
-- Also if it was deleted, and by any of the IDs that it had before it was joined with others.
SELECT * FROM products
WHERE id = coalesce((SELECT root_id FROM joined_records WHERE record_id = sqlc.arg(id)), sqlc.arg(id));

-- name: ListProductsByBarcode :many
-- The newest first. There is more than one if two PCs used it without knowing.
SELECT * FROM products WHERE barcode = ? AND deleted_at IS NULL ORDER BY created_at DESC, id DESC;

-- name: GetLastCreation :one
SELECT CAST(coalesce(max(created_at), 0) AS INTEGER) FROM products;

-- name: SaveProduct :exec
INSERT INTO products (
    id, created_at, name, search_name, barcode, cost_cents, formula, image_hash, quantity, deleted_at, is_example, created_in
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE
SET created_at = excluded.created_at, name = excluded.name, search_name = excluded.search_name, barcode = excluded.barcode,
    cost_cents = excluded.cost_cents, formula = excluded.formula, image_hash = excluded.image_hash,
    quantity = excluded.quantity, deleted_at = excluded.deleted_at, is_example = excluded.is_example,
    created_in = excluded.created_in;

-- name: DeleteProduct :exec
-- Only for one that is now part of another. What the user deletes is only hidden.
DELETE FROM products WHERE id = ?;

-- name: MoveQuantity :exec
-- Not for a product that was joined with others, whose count may not be of all of them.
UPDATE products SET quantity = quantity + sqlc.arg(units) WHERE id = sqlc.arg(id);

-- name: AddStockMove :exec
INSERT INTO stock_moves (product_id, units) VALUES (?, ?)
ON CONFLICT (product_id) DO UPDATE SET units = units + excluded.units;

-- name: ListStockMoves :many
-- Those of a product, by each of the IDs that it had if it was joined with others. All of them are there, also those
-- that did not move.
SELECT CAST(ids.id AS TEXT) AS product_id, CAST(coalesce(units, 0) AS INTEGER) AS units
FROM (
    SELECT CAST(sqlc.arg(id) AS TEXT) AS id
    UNION
    SELECT record_id FROM joined_records
    WHERE root_id = (SELECT root_id FROM joined_records WHERE record_id = sqlc.arg(id))
) AS ids
LEFT JOIN stock_moves ON stock_moves.product_id = ids.id
ORDER BY product_id;

-- name: ListDisputedProducts :many
-- Those that exist and of which something was said more than once, or that somebody deleted. What was said may still be
-- the same. The halves are apart because only the first one, which is almost all, can follow the primary key.
SELECT * FROM products WHERE deleted_at IS NULL AND id IN (
    SELECT record_id FROM field_versions GROUP BY record_id, field HAVING count(*) > 1 OR field = 'deleted'
    UNION
    SELECT root_id FROM joined_records JOIN field_versions ON field_versions.record_id = joined_records.record_id
    WHERE field <> 'count'
    GROUP BY root_id, field HAVING count(*) > 1 OR field = 'deleted'
    UNION
    -- The units that were counted apart are added, so there is nothing to decide unless somebody counted them together.
    SELECT root_id FROM joined_records
    JOIN field_versions ON field_versions.record_id = joined_records.record_id AND field_versions.field = 'count'
    JOIN events ON events.run_id = field_versions.run_id AND events.number = field_versions.number
    GROUP BY root_id HAVING count(*) > 1 AND count(events.data -> '$.changes.count.value.of') > 0
);

-- name: ListProductsWithRepeatedBarcode :many
SELECT * FROM products WHERE deleted_at IS NULL AND barcode IN (
    SELECT barcode FROM products WHERE deleted_at IS NULL AND barcode IS NOT NULL GROUP BY barcode HAVING count(*) > 1
) ORDER BY barcode, created_at, id;

-- name: ListProductsWithRepeatedName :many
-- Without those whose barcodes say that they are not the same one.
SELECT * FROM products WHERE deleted_at IS NULL AND is_example = 0 AND search_name IN (
    SELECT search_name FROM products WHERE deleted_at IS NULL AND is_example = 0
    GROUP BY search_name HAVING count(*) > 1 AND count(barcode) < count(*)
) ORDER BY search_name, created_at, id;

-- name: ListDistinctProducts :many
-- By the IDs that the products have now.
SELECT CAST(coalesce(product.root_id, product_id) AS TEXT) AS product_id, CAST(coalesce(other.root_id, other_id) AS TEXT) AS other_id
FROM distinct_products
LEFT JOIN joined_records AS product ON product.record_id = product_id
LEFT JOIN joined_records AS other ON other.record_id = other_id;

-- name: ListSeparableRecords :many
-- The IDs of the products that are now a part of one, with its own.
SELECT record_id FROM joined_records
WHERE root_id = (SELECT product.root_id FROM joined_records AS product WHERE product.record_id = ?) AND is_separated = 0
ORDER BY record_id;

-- name: SeparateRecord :execrows
UPDATE joined_records SET is_separated = 1 WHERE record_id = ?;

-- name: ListProductEvents :many
-- Those about the products that were joined with one, and about it, in the order in which they arrived. Without the +,
-- SQLite would not search in the index events_of_products, but go through all of it.
SELECT events.* FROM joined_records AS joined
CROSS JOIN events ON events.data ->> 'id' = +joined.record_id AND events.type IN ('product_changed', 'products_joined')
WHERE joined.root_id = (SELECT product.root_id FROM joined_records AS product WHERE product.record_id = ?)
ORDER BY events.position;

-- name: SaveDistinctProducts :exec
INSERT INTO distinct_products (product_id, other_id) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteExampleProducts :exec
DELETE FROM products WHERE is_example = 1;

-- name: SaveImage :exec
INSERT INTO images (hash, media_type, content) VALUES (?, ?, ?) ON CONFLICT (hash) DO NOTHING;

-- name: GetImage :one
SELECT media_type, content FROM images WHERE hash = ?;

-- name: ListSavedImages :many
SELECT hash FROM images WHERE hash IN (sqlc.slice(hashes));

-- name: DeleteUnusedImage :exec
DELETE FROM images WHERE hash = ? AND NOT EXISTS (SELECT 1 FROM products WHERE image_hash = images.hash);

-- name: ListMissingImages :many
-- Those of the products that did not arrive yet, also the ones that are still to be chosen.
SELECT DISTINCT CAST(events.data ->> '$.changes.image.value' AS TEXT) AS hash
FROM field_versions
JOIN events ON events.run_id = field_versions.run_id AND events.number = field_versions.number
WHERE field_versions.field = 'image'
  -- An event that is damaged, or of a newer version, may have none.
  AND events.data ->> '$.changes.image.value' <> ''
  AND NOT EXISTS (SELECT 1 FROM images WHERE images.hash = events.data ->> '$.changes.image.value')
ORDER BY 1;

-- name: ListEventImages :many
-- Those that ListMissingImages would list if they were not there.
SELECT hash, CAST(length(content) AS INTEGER) AS bytes FROM images
WHERE hash IN (
    SELECT events.data ->> '$.changes.image.value' FROM field_versions
    JOIN events ON events.run_id = field_versions.run_id AND events.number = field_versions.number
    WHERE field_versions.field = 'image'
);

-- name: DeleteEventImages :exec
-- The same ones.
DELETE FROM images
WHERE hash IN (
    SELECT events.data ->> '$.changes.image.value' FROM field_versions
    JOIN events ON events.run_id = field_versions.run_id AND events.number = field_versions.number
    WHERE field_versions.field = 'image'
);

-- name: IsImageUsed :one
-- Also by a change that is still to be chosen.
SELECT CAST(EXISTS (SELECT 1 FROM products WHERE image_hash = sqlc.arg(hash)) OR EXISTS (
    SELECT 1 FROM field_versions
    JOIN events ON events.run_id = field_versions.run_id AND events.number = field_versions.number
    WHERE field_versions.field = 'image' AND events.data ->> '$.changes.image.value' = CAST(sqlc.arg(hash) AS TEXT)
) AS BOOLEAN);
