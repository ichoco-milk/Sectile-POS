-- Lets the app see the transfers that arrive to the account of the shop.

-- What the customers transfer to, which is the same in every PC. It is empty until somebody writes it.
-- What lets a PC look at the account is a secret, and is in a file of its own.
ALTER TABLE payment_settings ADD COLUMN transfer_alias TEXT NOT NULL DEFAULT '';

-- The transfer that the app saw arrive for this payment, by its ID in Mercado Pago. It is NULL in the others,
-- such as one that the cashier checked. It is not unique, because two PCs may use one without seeing each other.
ALTER TABLE payments ADD COLUMN transfer_id TEXT;

CREATE INDEX payments_by_transfer ON payments (transfer_id) WHERE transfer_id IS NOT NULL;
