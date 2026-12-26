-- Lets the shop invoice its sales with ARCA, the tax agency of Argentina.

-- Who invoices, which is the same in every PC. What lets each PC do it is a secret, and is in a file of its own.
CREATE TABLE invoice_settings (
    -- 'registered' is a responsable inscripto. It is empty until somebody says it.
    condition            TEXT NOT NULL CHECK (condition IN ('', 'monotributo', 'registered')),
    -- 11 digits, or empty.
    cuit                 TEXT NOT NULL,
    name                 TEXT NOT NULL,
    address              TEXT NOT NULL,
    -- The number of the ingresos brutos, as the shop writes it.
    gross_income         TEXT NOT NULL,
    -- A date, as in 2026-12-25, or empty.
    started_on           TEXT NOT NULL,
    -- From this total on, a final consumer has to say who they are. ARCA changes it now and then.
    identify_from_cents  INTEGER NOT NULL CHECK (identify_from_cents > 0),
    -- The IVA of what was sold without one in its price, in basis points, or -1 if it is exempt.
    default_vat          INTEGER NOT NULL CHECK (default_vat >= -1)
) STRICT;
INSERT INTO invoice_settings VALUES ('', '', '', '', '', '', 1000000000, 2100);

-- The invoices, and the credit notes that undo them. All comes from the events about each one, which say more.
CREATE TABLE invoices (
    id            TEXT PRIMARY KEY,
    sale_id       TEXT NOT NULL,
    -- Those of the environment for tests of ARCA are worth nothing.
    is_test       INTEGER NOT NULL CHECK (is_test IN (0, 1)),
    -- The number that ARCA gives to each type, such as 6 for an invoice B.
    type          INTEGER NOT NULL,
    -- The invoice that a credit note undoes. It is NULL in the others.
    credited_id   TEXT,
    point_of_sale INTEGER NOT NULL,
    total_cents   INTEGER NOT NULL,
    -- The event that asked for it. Its PC is the one that talks to ARCA.
    run_id        TEXT NOT NULL,
    event_number  INTEGER NOT NULL,
    requested_at  INTEGER NOT NULL,
    status        TEXT NOT NULL CHECK (status IN ('pending', 'authorized', 'rejected', 'discarded')),
    -- How many times it was given a number to send it to ARCA, and the last one, with its date. ARCA may not have it.
    attempt       INTEGER NOT NULL,
    number        INTEGER CHECK (number > 0),
    day           TEXT,
    -- What makes it valid, and until when. They are NULL unless it is authorized.
    cae           TEXT,
    cae_due       TEXT,
    -- What ARCA said about it, as a JSON list.
    notes         TEXT NOT NULL,
    CHECK ((status = 'authorized') = (cae IS NOT NULL AND cae_due IS NOT NULL AND number IS NOT NULL AND day IS NOT NULL))
) STRICT, WITHOUT ROWID;
CREATE INDEX invoices_by_sale ON invoices (sale_id);
CREATE INDEX invoices_by_time ON invoices (requested_at DESC, id);
-- They are few, and are looked for all the time.
CREATE INDEX invoices_unfinished ON invoices (requested_at) WHERE status <> 'authorized';
CREATE INDEX sales_cancelled ON sales (id) WHERE cancelled_at IS NOT NULL;
-- To know the last numbers that this shop used.
CREATE INDEX invoices_by_number ON invoices (point_of_sale, type, number);

-- An index without the CAST would not be used, because a text is not compared as what has no type.
CREATE INDEX events_of_invoices ON events (CAST(data ->> '$.id' AS TEXT))
WHERE type IN ('invoice_requested', 'invoice_sent', 'invoice_authorized', 'invoice_rejected', 'invoice_discarded');
-- To find which taxes were in the price of what a sale sold.
CREATE INDEX events_of_sales ON events (CAST(data ->> '$.id' AS TEXT)) WHERE type = 'sale_made';

-- The invoices, with what tells them apart and what is left to do.
CREATE VIEW listed_invoices AS
SELECT invoices.*,
       coalesce(sales.ticket_letter, '') AS ticket_letter,
       coalesce(sales.ticket_number, 0) AS ticket_number,
       CAST(coalesce(events.data ->> '$.receiver.name', '') AS TEXT) AS receiver,
       coalesce(runs.device_id, '') AS device_id,
       coalesce(devices.name, '') AS device_name,
       CASE
           -- It was rejected, and nobody asked for another one.
           WHEN status = 'rejected' AND (sales.cancelled_at IS NULL OR credited_id IS NOT NULL) AND NOT EXISTS (
               SELECT 1 FROM invoices AS others
               WHERE others.sale_id = invoices.sale_id AND others.is_test = invoices.is_test
                 AND others.credited_id IS invoices.credited_id AND others.status IN ('pending', 'authorized')
           ) THEN 'retry'
           -- The sale was cancelled, but for ARCA it goes on.
           WHEN status = 'authorized' AND credited_id IS NULL AND sales.cancelled_at IS NOT NULL AND NOT EXISTS (
               SELECT 1 FROM invoices AS credits
               WHERE credits.sale_id = invoices.sale_id AND credits.credited_id = invoices.id
                 AND credits.status IN ('pending', 'authorized')
           ) THEN 'credit'
           ELSE ''
       END AS needs
FROM invoices
JOIN events ON events.run_id = invoices.run_id AND events.number = invoices.event_number
JOIN runs ON runs.id = invoices.run_id
LEFT JOIN devices ON devices.id = runs.device_id
LEFT JOIN sales ON sales.id = invoices.sale_id;
