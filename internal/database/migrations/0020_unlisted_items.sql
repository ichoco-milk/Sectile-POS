-- Lets a sale have what is not in the inventory yet, to add it later.

-- Whether the user sold it without adding it. Its product_id is the one that the product gets when it is added, so
-- the sale and its units are already of that product.
ALTER TABLE sale_items ADD COLUMN is_unlisted INTEGER NOT NULL DEFAULT 0 CHECK (is_unlisted IN (0, 1));
-- What was scanned to sell it. Empty if it was written, or if it is of the inventory, whose barcodes are in products.
ALTER TABLE sale_items ADD COLUMN barcode TEXT NOT NULL DEFAULT '';

CREATE INDEX unlisted_sale_items ON sale_items (product_id) WHERE is_unlisted = 1;

-- Those that the user will not add.
CREATE TABLE dismissed_products (
    product_id TEXT PRIMARY KEY
) STRICT, WITHOUT ROWID;
