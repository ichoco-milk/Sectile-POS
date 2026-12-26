-- Lets somebody decide about what several PCs did without seeing each other.

-- Two PCs can add the same product, or the same variable, each one with its own ID. Once somebody says
-- that they are the same, all that was said about any of them is about one, whose ID is the lowest of
-- them. The other row is gone, but not its ID: a sale, or a PC that did not know it yet, can still use it.
CREATE TABLE joined_records (
    record_id    TEXT PRIMARY KEY,
    -- The ID that the tables have for it. That record is here too, with itself.
    root_id      TEXT NOT NULL,
    -- Whether somebody said later that it was not the same one. What it was is now another record, with an ID of its own,
    -- but what is still said about this ID stays here.
    is_separated INTEGER NOT NULL DEFAULT 0 CHECK (is_separated IN (0, 1))
) STRICT, WITHOUT ROWID;
CREATE INDEX joined_records_by_root ON joined_records (root_id);
-- To find what each product was before it was joined.
CREATE INDEX events_of_products ON events (data ->> 'id') WHERE type IN ('product_changed', 'products_joined');

-- Those that look like the same product, and that somebody said are not. So nobody is asked again.
CREATE TABLE distinct_products (
    product_id TEXT NOT NULL,
    other_id   TEXT NOT NULL CHECK (other_id > product_id),
    PRIMARY KEY (product_id, other_id)
) STRICT, WITHOUT ROWID;

-- The run in which it was created, which tells in which PC. It is NULL for the examples.
ALTER TABLE products ADD COLUMN created_in TEXT;
UPDATE products SET created_in = created.run_id
FROM (
    SELECT data ->> 'id' AS product_id, min(run_id) AS run_id FROM events
    WHERE type = 'product_changed' AND data ->> 'createdAt' IS NOT NULL
    GROUP BY product_id
) AS created
WHERE created.product_id = products.id AND is_example = 0;
