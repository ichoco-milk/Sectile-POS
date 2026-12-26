-- name: GetPaymentSettings :one
SELECT * FROM payment_settings;

-- name: SavePaymentSettings :exec
UPDATE payment_settings SET cash_step_cents = ?, transfer_alias = ?;

-- name: IsTransferUsed :one
-- Whether it paid a sale. One that was cancelled does not count, because it may be charged again.
SELECT CAST(EXISTS (
    SELECT 1 FROM payments JOIN sales ON sales.id = payments.sale_id
    WHERE payments.transfer_id = CAST(sqlc.arg(transfer_id) AS TEXT) AND sales.cancelled_at IS NULL
) AS BOOLEAN);

-- name: HasUnseenTransfer :one
-- Whether a sale was charged lately with a transfer of this amount that the app did not see. The day only
-- makes it use the index.
SELECT CAST(EXISTS (
    SELECT 1 FROM sales JOIN payments ON payments.sale_id = sales.id
    WHERE sales.day >= sqlc.arg(day) AND sales.sold_at >= sqlc.arg(since) AND sales.cancelled_at IS NULL
      AND payments.method = 'transfer' AND payments.transfer_id IS NULL AND payments.amount_cents = sqlc.arg(amount_cents)
) AS BOOLEAN);

-- name: CountPCsWith :one
-- How many PCs are in the network of this one, with itself. It is 0 if it is in none.
SELECT count(DISTINCT members.device_id)
FROM memberships JOIN members ON members.network_id = memberships.network_id
WHERE memberships.device_id = ? AND memberships.is_out = 0;
