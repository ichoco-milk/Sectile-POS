-- name: GetPaymentSettings :one
SELECT * FROM payment_settings;

-- name: SavePaymentSettings :exec
UPDATE payment_settings SET cash_step_cents = ?;
