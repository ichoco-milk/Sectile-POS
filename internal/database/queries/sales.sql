-- name: GetSale :one
SELECT * FROM sales WHERE id = ?;

-- name: ListSaleItems :many
SELECT * FROM sale_items WHERE sale_id = ? ORDER BY position;

-- name: ListPayments :many
SELECT * FROM payments WHERE sale_id = ? ORDER BY position;

-- name: ListSalesOfDay :many
-- The last ones first, with the first thing that each one sold and all that it was paid with.
SELECT sales.*, sale_items.name AS first_item,
       CAST((SELECT count(*) FROM sale_items WHERE sale_id = sales.id) AS INTEGER) AS item_count,
       CAST((SELECT sum(amount_cents) FROM payments WHERE sale_id = sales.id) AS INTEGER) AS paid_cents,
       CAST((SELECT json_group_array(method) FROM payments WHERE sale_id = sales.id) AS TEXT) AS methods
FROM sales JOIN sale_items ON sale_items.sale_id = sales.id AND sale_items.position = 0
WHERE day = sqlc.arg(day)
ORDER BY sold_at DESC, ticket_number DESC
LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(skip);

-- name: CountSalesOfDay :one
SELECT count(*) AS total, count(cancelled_at) AS cancelled FROM sales WHERE day = ?;

-- name: CountSales :one
-- Without the examples, which are only in this PC.
SELECT count(*) AS total, count(cancelled_at) AS cancelled FROM sales WHERE is_example = 0;

-- name: SumSalesOfDay :many
-- What the sales of a day were paid with, without those that were cancelled.
SELECT method, CAST(sum(amount_cents) AS INTEGER) AS amount_cents
FROM sales JOIN payments ON payments.sale_id = sales.id
WHERE day = ? AND cancelled_at IS NULL
GROUP BY method
ORDER BY method;

-- name: GetDaysAround :one
-- The closest ones with sales, or empty texts.
SELECT CAST(coalesce((SELECT max(before.day) FROM sales AS before WHERE before.day < sqlc.arg(day)), '') AS TEXT) AS previous,
       CAST(coalesce((SELECT min(after.day) FROM sales AS after WHERE after.day > sqlc.arg(day)), '') AS TEXT) AS next;

-- name: GetLastTicketNumber :one
SELECT CAST(coalesce(max(ticket_number), 0) AS INTEGER) FROM sales WHERE ticket_letter = ?;

-- name: CreateSale :exec
INSERT INTO sales (id, ticket_letter, ticket_number, sold_at, day, is_example) VALUES (?, ?, ?, ?, ?, ?);

-- name: CreateSaleItem :exec
INSERT INTO sale_items (sale_id, position, product_id, name, quantity, price_cents) VALUES (?, ?, ?, ?, ?, ?);

-- name: CreatePayment :exec
INSERT INTO payments (sale_id, position, method, amount_cents, received_cents) VALUES (?, ?, ?, ?, ?);

-- name: CancelSale :exec
UPDATE sales SET cancelled_at = ? WHERE id = ?;

-- name: GetLastEventOfSale :one
-- The last of those that say what a sale sold. There is only one unless the screen asked again after
-- restoring an old copy, so there is no index for this.
SELECT run_id, number FROM events
WHERE type = 'sale_made' AND data ->> '$.id' = CAST(sqlc.arg(id) AS TEXT)
ORDER BY occurred_at DESC, run_id DESC, number DESC
LIMIT 1;

-- name: DeleteSale :exec
DELETE FROM sales WHERE id = ?;

-- name: DeleteExampleSales :exec
DELETE FROM sales WHERE is_example = 1;
