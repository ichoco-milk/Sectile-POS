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

-- name: ListSaleSizesAfter :many
-- The next ones in the order in which they were made, with how many things each one sold.
SELECT sales.day, sales.sold_at, sales.ticket_number, sales.id, sales.cancelled_at,
       CAST((SELECT count(*) FROM sale_items WHERE sale_id = sales.id) AS INTEGER) AS item_count
FROM sales
WHERE (sales.day, sales.sold_at, sales.ticket_number, sales.id) > (sqlc.arg(after_day), CAST(sqlc.arg(after_sold_at) AS INTEGER), CAST(sqlc.arg(after_ticket) AS INTEGER), sqlc.arg(after_id)) AND sales.day <= sqlc.arg(last_day)
ORDER BY sales.day, sales.sold_at, sales.ticket_number, sales.id
LIMIT sqlc.arg(batch_size);

-- name: ListSalesAfter :many
-- The next ones in that order until one, either those that were cancelled or the others.
SELECT sales.*,
       CAST((SELECT coalesce(sum(quantity * price_cents), 0) FROM sale_items WHERE sale_id = sales.id) AS INTEGER) AS total_cents,
       CAST((SELECT coalesce(sum(amount_cents), 0) FROM payments WHERE sale_id = sales.id AND method = 'cash') AS INTEGER) AS cash_cents,
       CAST((SELECT coalesce(sum(amount_cents), 0) FROM payments WHERE sale_id = sales.id AND method = 'transfer') AS INTEGER) AS transfer_cents,
       CAST((SELECT coalesce(sum(amount_cents), 0) FROM payments WHERE sale_id = sales.id) AS INTEGER) AS paid_cents
FROM sales
WHERE (sales.day, sales.sold_at, sales.ticket_number, sales.id) > (sqlc.arg(after_day), CAST(sqlc.arg(after_sold_at) AS INTEGER), CAST(sqlc.arg(after_ticket) AS INTEGER), sqlc.arg(after_id))
  AND (sales.day, sales.sold_at, sales.ticket_number, sales.id) <= (sqlc.arg(until_day), CAST(sqlc.arg(until_sold_at) AS INTEGER), CAST(sqlc.arg(until_ticket) AS INTEGER), sqlc.arg(until_id))
  AND (sales.cancelled_at IS NOT NULL) = CAST(sqlc.arg(is_cancelled) AS BOOLEAN)
ORDER BY sales.day, sales.sold_at, sales.ticket_number, sales.id
LIMIT sqlc.arg(batch_size);

-- name: ListSoldItemsAfter :many
-- The next things that the sales until one sold, in the same order, without those of the cancelled ones. After a sale come the
-- things that it still has after a position. A product that was deleted still has its barcode.
SELECT sales.id AS sale_id, sales.ticket_letter, sales.ticket_number, sales.sold_at, sales.day,
       sale_items.position, sale_items.name, sale_items.quantity, sale_items.price_cents,
       (SELECT barcode FROM products
        WHERE id = coalesce((SELECT root_id FROM joined_records WHERE record_id = sale_items.product_id), sale_items.product_id)) AS barcode
FROM sales JOIN sale_items ON sale_items.sale_id = sales.id
WHERE (sales.day, sales.sold_at, sales.ticket_number, sales.id) >= (sqlc.arg(after_day), CAST(sqlc.arg(after_sold_at) AS INTEGER), CAST(sqlc.arg(after_ticket) AS INTEGER), sqlc.arg(after_id))
  AND (sales.day, sales.sold_at, sales.ticket_number, sales.id) <= (sqlc.arg(until_day), CAST(sqlc.arg(until_sold_at) AS INTEGER), CAST(sqlc.arg(until_ticket) AS INTEGER), sqlc.arg(until_id))
  AND (sales.id <> sqlc.arg(after_id) OR sale_items.position > sqlc.arg(after_position))
  AND sales.cancelled_at IS NULL
ORDER BY sales.day, sales.sold_at, sales.ticket_number, sales.id, sale_items.position
LIMIT sqlc.arg(batch_size);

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
INSERT INTO sale_items (sale_id, position, product_id, name, quantity, price_cents, is_unlisted, barcode) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: CreatePayment :exec
INSERT INTO payments (sale_id, position, method, amount_cents, received_cents, transfer_id) VALUES (?, ?, ?, ?, ?, ?);

-- name: CancelSale :exec
UPDATE sales SET cancelled_at = ? WHERE id = ?;

-- name: GetLastEventOfSale :one
-- The last of those that say what a sale sold. There is only one unless the screen asked again after
-- restoring an old copy.
SELECT run_id, number FROM events
WHERE type = 'sale_made' AND CAST(data ->> '$.id' AS TEXT) = CAST(sqlc.arg(id) AS TEXT)
ORDER BY occurred_at DESC, run_id DESC, number DESC
LIMIT 1;

-- name: DeleteSale :exec
DELETE FROM sales WHERE id = ?;

-- name: DeleteExampleSales :exec
DELETE FROM sales WHERE is_example = 1;

-- name: ListPendingProducts :many
-- What was sold without being in the inventory and is still not there, with what was sold last at the end. The name and the price
-- are those of the last sale: SQLite takes them from the row of the max, as long as there is no other max nor min. One that was added and then deleted, or joined with
-- another one, is not pending.
SELECT sale_items.product_id, sale_items.name, sale_items.price_cents,
       -- A sale can have the same thing twice, with another price. The last one counts.
       CAST(max(sales.sold_at * 1000 + sale_items.position) AS INTEGER) AS last_sold,
       CAST((
           SELECT max(scanned.barcode) FROM sale_items AS scanned
           WHERE scanned.is_unlisted = 1 AND scanned.product_id = sale_items.product_id
       ) AS TEXT) AS barcode,
       CAST(sum(sale_items.quantity) AS INTEGER) AS units
FROM sale_items JOIN sales ON sales.id = sale_items.sale_id
WHERE sale_items.is_unlisted = 1 AND sales.cancelled_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM products WHERE products.id = sale_items.product_id)
  AND NOT EXISTS (SELECT 1 FROM joined_records WHERE joined_records.record_id = sale_items.product_id)
  AND NOT EXISTS (SELECT 1 FROM dismissed_products WHERE dismissed_products.product_id = sale_items.product_id)
GROUP BY sale_items.product_id
ORDER BY last_sold, sale_items.product_id;

-- name: DismissProduct :exec
INSERT INTO dismissed_products (product_id) VALUES (?) ON CONFLICT DO NOTHING;

-- name: ListDismissedProducts :many
SELECT product_id FROM dismissed_products ORDER BY product_id;
