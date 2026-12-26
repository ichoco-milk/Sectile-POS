-- What the shop sells, and how it charges.

-- A sale does not change, and the products do. So it keeps its own copy of what it needs of them.
-- What no screen shows yet, such as the cost and the taxes of that day, is only in its event.
CREATE TABLE sales (
    -- The screen makes it. If it asks again because the answer was lost, it is still the same sale.
    id            TEXT PRIMARY KEY,
    -- What people call it by, as in A-0012. Each PC has its own letter. Restoring an old copy uses
    -- some numbers again.
    ticket_letter TEXT NOT NULL CHECK (ticket_letter <> ''),
    ticket_number INTEGER NOT NULL CHECK (ticket_number > 0),
    sold_at       INTEGER NOT NULL,
    -- The date that it was in the shop, as in 2026-12-25.
    day           TEXT NOT NULL CHECK (day IS date(day)),
    -- NULL unless it was cancelled.
    cancelled_at  INTEGER,
    -- Whether all that it sold are examples. Like them, it has no events and is deleted with them.
    is_example    INTEGER NOT NULL CHECK (is_example IN (0, 1))
) STRICT;

CREATE INDEX sales_by_day ON sales (day, sold_at);
-- To give the next number.
CREATE INDEX sales_by_ticket ON sales (ticket_letter, ticket_number);

CREATE TABLE sale_items (
    sale_id     TEXT NOT NULL REFERENCES sales (id) ON DELETE CASCADE,
    -- Its place in the sale.
    position    INTEGER NOT NULL,
    -- Not a foreign key, because the examples are deleted for good.
    product_id  TEXT NOT NULL,
    name        TEXT NOT NULL,
    quantity    INTEGER NOT NULL CHECK (quantity > 0),
    -- Of each unit.
    price_cents INTEGER NOT NULL CHECK (price_cents >= 0),
    PRIMARY KEY (sale_id, position)
) STRICT, WITHOUT ROWID;

CREATE TABLE payments (
    sale_id        TEXT NOT NULL REFERENCES sales (id) ON DELETE CASCADE,
    position       INTEGER NOT NULL,
    -- One of internal/payments. A newer version may have others.
    method         TEXT NOT NULL CHECK (method <> ''),
    -- What it pays of the sale. In cash it may be a bit less than the items, because it is rounded.
    amount_cents   INTEGER NOT NULL CHECK (amount_cents >= 0),
    -- What the customer handed over, whose rest is the change. NULL if nobody wrote it.
    received_cents INTEGER CHECK (received_cents >= amount_cents),
    PRIMARY KEY (sale_id, position)
) STRICT, WITHOUT ROWID;

CREATE TABLE payment_settings (
    -- There is only one.
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    -- What is paid in cash is rounded down to a multiple of this, because there are no coins for the
    -- rest. With 1 it is not rounded.
    cash_step_cents INTEGER NOT NULL CHECK (cash_step_cents > 0)
) STRICT;

-- 10 pesos, the smallest bill.
INSERT INTO payment_settings (id, cash_step_cents) VALUES (1, 1000);
