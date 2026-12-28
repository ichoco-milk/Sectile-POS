-- Lets the shop give its customers a receipt of each sale, which is not an invoice.

-- What the receipts say of the shop and how they look, which is the same in every PC. There is only one.
CREATE TABLE receipt_settings (
    id      INTEGER PRIMARY KEY CHECK (id = 1),
    -- Any of these can be empty, and then the receipts leave it out.
    name    TEXT NOT NULL,
    address TEXT NOT NULL,
    phone   TEXT NOT NULL,
    social  TEXT NOT NULL,
    -- What they say at the end.
    message TEXT NOT NULL,
    -- A JPEG, PNG or WebP image, or empty.
    logo    BLOB NOT NULL,
    -- JSON, as internal/receipts writes it. It is empty until somebody changes it.
    design  TEXT NOT NULL
) STRICT;
INSERT INTO receipt_settings VALUES (1, '', '', '', '', '', x'', '');
