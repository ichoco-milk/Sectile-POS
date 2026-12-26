-- name: ListVariables :many
-- Also the deleted ones.
SELECT * FROM variables ORDER BY id;

-- name: GetVariable :one
-- Also if it was deleted, and by any of the IDs that it had before it was joined with others.
SELECT * FROM variables
WHERE id = coalesce((SELECT root_id FROM joined_records WHERE record_id = sqlc.arg(id)), sqlc.arg(id));

-- name: ListDisputedVariables :many
-- As ListDisputedProducts, but there are few variables.
SELECT * FROM variables WHERE deleted_at IS NULL AND EXISTS (
    SELECT 1 FROM field_versions
    WHERE record_id = variables.id OR record_id IN (SELECT record_id FROM joined_records WHERE root_id = variables.id)
    GROUP BY field HAVING count(*) > 1 OR field = 'deleted'
);

-- name: ListJoinedVariables :many
-- The IDs that some variables also had, with the one that the table has for them.
SELECT record_id, root_id FROM joined_records JOIN variables ON variables.id = root_id WHERE record_id <> root_id;

-- name: DeleteVariable :exec
-- Only for one that is now part of another. What the user deletes is only hidden.
DELETE FROM variables WHERE id = ?;

-- name: SaveVariable :exec
INSERT INTO variables (id, name, formula, is_tax, deleted_at) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE
SET name = excluded.name, formula = excluded.formula, is_tax = excluded.is_tax, deleted_at = excluded.deleted_at;

-- name: CountProductsByFormula :many
SELECT formula, count(*) AS product_count FROM products
WHERE formula IS NOT NULL AND deleted_at IS NULL
GROUP BY formula;
