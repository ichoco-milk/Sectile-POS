-- name: GetInvoiceSettings :one
SELECT * FROM invoice_settings;

-- name: SaveInvoiceSettings :exec
UPDATE invoice_settings SET condition = ?, cuit = ?, name = ?, address = ?, gross_income = ?, started_on = ?,
    identify_from_cents = ?, default_vat = ?;

-- name: ListInvoiceEvents :many
-- All that was said about an invoice.
SELECT * FROM events
WHERE type IN ('invoice_requested', 'invoice_sent', 'invoice_authorized', 'invoice_rejected', 'invoice_discarded')
  AND CAST(data ->> '$.id' AS TEXT) = CAST(sqlc.arg(id) AS TEXT)
ORDER BY run_id, number;

-- name: SaveInvoice :exec
INSERT INTO invoices (
    id, sale_id, is_test, type, credited_id, point_of_sale, total_cents, run_id, event_number, requested_at,
    status, attempt, number, day, cae, cae_due, notes
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    status = excluded.status, attempt = excluded.attempt, number = excluded.number, day = excluded.day,
    cae = excluded.cae, cae_due = excluded.cae_due, notes = excluded.notes;

-- name: GetInvoice :one
-- With the event that asked for it.
SELECT sqlc.embed(invoices), events.data FROM invoices
JOIN events ON events.run_id = invoices.run_id AND events.number = invoices.event_number
WHERE invoices.id = ?;

-- name: ListInvoices :many
-- The last ones first.
SELECT * FROM listed_invoices ORDER BY requested_at DESC, id LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(skip);

-- name: ListInvoicesOfSale :many
SELECT * FROM listed_invoices WHERE sale_id = ? ORDER BY requested_at DESC, id;

-- name: ListInvoicesToCheck :many
-- Those that somebody has to do something about, the last ones first.
SELECT * FROM listed_invoices
WHERE listed_invoices.id IN (
    SELECT invoices.id FROM invoices WHERE status <> 'authorized' AND status = 'rejected'
    UNION ALL
    SELECT invoices.id FROM sales JOIN invoices ON invoices.sale_id = sales.id
    WHERE cancelled_at IS NOT NULL AND status = 'authorized'
) AND listed_invoices.is_test = sqlc.arg(is_test) AND needs <> ''
ORDER BY listed_invoices.requested_at DESC, listed_invoices.id
LIMIT sqlc.arg(count);

-- name: GetPendingInvoices :one
-- How many there are, and since when, or 0.
SELECT count(*) AS total, CAST(coalesce(min(requested_at), 0) AS INTEGER) AS oldest
FROM invoices WHERE status <> 'authorized' AND status = 'pending' AND is_test = ?;

-- name: CountInvoices :one
SELECT count(*) FROM invoices;

-- name: CountInvoicesByStatus :many
SELECT status, is_test, count(*) AS total FROM invoices GROUP BY status, is_test ORDER BY status, is_test;

-- name: ListUnfinishedInvoices :many
-- Those of a PC that ARCA has to be asked about. One that was discarded may have been sent before.
SELECT invoices.id FROM invoices JOIN runs ON runs.id = invoices.run_id
WHERE runs.device_id = CAST(sqlc.arg(device_id) AS TEXT) AND status <> 'authorized'
  AND (status = 'pending' OR status = 'discarded' AND number IS NOT NULL)
ORDER BY requested_at, invoices.id;

-- name: IsInvoiceNumberKnown :one
SELECT CAST(EXISTS (
    SELECT 1 FROM invoices WHERE point_of_sale = ? AND type = ? AND number = CAST(sqlc.arg(number) AS INTEGER) AND is_test = ?
) AS BOOLEAN);

-- name: IsPointOfSaleTaken :one
-- Whether another PC invoiced with it.
SELECT CAST(EXISTS (
    SELECT 1 FROM invoices JOIN runs ON runs.id = invoices.run_id
    WHERE point_of_sale = sqlc.arg(point_of_sale) AND is_test = sqlc.arg(is_test) AND runs.device_id <> CAST(sqlc.arg(device_id) AS TEXT)
) AS BOOLEAN);

-- name: GetSaleEvent :one
-- What a sale sold, as its event says it. There is only one unless the screen asked again after restoring an old copy.
SELECT data FROM events
WHERE type = 'sale_made' AND CAST(data ->> '$.id' AS TEXT) = CAST(sqlc.arg(id) AS TEXT)
ORDER BY run_id DESC, number DESC
LIMIT 1;

-- name: ListSalesWithoutInvoice :many
-- Those of some sales that can be invoiced, and have no invoice that ARCA authorized or may still do.
SELECT sales.id
FROM json_each(CAST(sqlc.arg(sale_ids) AS TEXT)) AS asked CROSS JOIN sales ON sales.id = asked.value
WHERE sales.cancelled_at IS NULL AND sales.is_example = 0
  AND EXISTS (SELECT 1 FROM payments WHERE payments.sale_id = sales.id AND payments.amount_cents > 0)
  AND NOT EXISTS (
      SELECT 1 FROM invoices
      WHERE invoices.sale_id = sales.id AND invoices.is_test = sqlc.arg(is_test) AND invoices.credited_id IS NULL
        AND invoices.status IN ('pending', 'authorized')
  );
