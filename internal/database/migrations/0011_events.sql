-- Prepares the data to be shared by several PCs. Each one will have all of it, and change it
-- without waiting for the others. So:
--
--   - what the user does is kept as events, which are what will travel;
--   - products have an ID that two PCs cannot both give, instead of 1, 2, 3;
--   - deleting hides, because another PC may still use what was deleted;
--   - the stock is the last count plus what moved, so that nobody overwrites a sale;
--   - images are known by their content.

-- Each time that the database is opened, a run starts, and its events are numbered 1, 2, 3.
-- With one numbering for each PC, restoring an old copy would use some numbers again, and the
-- other PCs would take the new events for those that they already have.
CREATE TABLE runs (
    id         TEXT PRIMARY KEY,
    -- In milliseconds since 1970, like every time.
    started_at INTEGER NOT NULL
) STRICT;

-- What the user did, one for each operation. The rest of the tables are only the result, and
-- can be made again from here. The packages of the domains say what goes in the data.
CREATE TABLE events (
    -- The order in which they reached this PC.
    position    INTEGER PRIMARY KEY,
    run_id      TEXT NOT NULL REFERENCES runs (id),
    number      INTEGER NOT NULL CHECK (number > 0),
    type        TEXT NOT NULL CHECK (type <> ''),
    data        TEXT NOT NULL CHECK (json_valid(data)),
    -- By the clock of the PC where it happened, which may be wrong. Never decide the order of
    -- two events with it.
    occurred_at INTEGER NOT NULL,
    UNIQUE (run_id, number)
) STRICT;

-- Whoever already has an event will never ask for it again. To correct one, add another.
CREATE TRIGGER events_do_not_change BEFORE UPDATE ON events
BEGIN SELECT raise(ABORT, 'events do not change'); END;
CREATE TRIGGER events_are_not_deleted BEFORE DELETE ON events
BEGIN SELECT raise(ABORT, 'events are not deleted'); END;

-- Which event gave each field the value that it has. A change says which ones it replaces, so
-- that two changes made without seeing each other are not taken for one after the other.
CREATE TABLE field_versions (
    -- The ID of a product or of a variable.
    record_id TEXT NOT NULL,
    -- Its key in the "changes" of the event.
    field     TEXT NOT NULL,
    run_id    TEXT NOT NULL,
    number    INTEGER NOT NULL,
    PRIMARY KEY (record_id, field, run_id, number),
    FOREIGN KEY (run_id, number) REFERENCES events (run_id, number)
) STRICT, WITHOUT ROWID;

CREATE TABLE images (
    -- The SHA-256 of the content, so that the same photo is kept once.
    hash       TEXT PRIMARY KEY CHECK (length(hash) = 64),
    media_type TEXT NOT NULL CHECK (media_type IN ('image/jpeg', 'image/png', 'image/webp')),
    content    BLOB NOT NULL
) STRICT;

CREATE TABLE new_variables (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL COLLATE NOCASE CHECK (name <> ''),
    formula    TEXT NOT NULL CHECK (formula <> ''),
    is_tax     INTEGER NOT NULL DEFAULT 0 CHECK (is_tax IN (0, 1)),
    -- NULL unless it was deleted. The formulas that use it still need what it stands for.
    deleted_at INTEGER
) STRICT;

CREATE TABLE new_products (
    id          TEXT PRIMARY KEY,
    -- The newest go first in the inventory. Those from before this column only keep their order.
    created_at  INTEGER NOT NULL,
    name        TEXT NOT NULL CHECK (trim(name) <> ''),
    -- The name as products.searchable writes it.
    search_name TEXT NOT NULL,
    -- What a scanner reads, as barcodes.Normalize writes it.
    barcode     TEXT CHECK (barcode <> ''),
    -- NULL when it is unknown.
    cost_cents  INTEGER CHECK (cost_cents >= 0),
    -- NULL in the products from before there were prices.
    formula     TEXT CHECK (formula <> ''),
    -- Not a foreign key, because a product can reach a PC before its photo.
    image_hash  TEXT,
    -- How many units there are: the last count, plus what moved after it. It goes below 0 if more
    -- is sold than what was counted.
    quantity    INTEGER NOT NULL,
    -- The sum of what came in and went out since the product exists. A count says how much it was by
    -- then, to know later what has moved without it.
    moved       INTEGER NOT NULL,
    -- NULL unless it was deleted.
    deleted_at  INTEGER,
    -- Examples are made up to try the app, and are deleted together. They have no events, so they never
    -- leave this PC. Saving one makes it a product like any other.
    is_example  INTEGER NOT NULL CHECK (is_example IN (0, 1))
) STRICT;

-- What there already was becomes the events of a first run, except for the examples.
INSERT INTO runs (id, started_at)
SELECT lower(format('%s-%s-4%s-%s%s-%s', hex(randomblob(4)), hex(randomblob(2)), substr(hex(randomblob(2)), 2),
                    substr('89ab', 1 + (random() & 3), 1), substr(hex(randomblob(2)), 2), hex(randomblob(6)))),
       CAST(unixepoch('subsec') * 1000 AS INTEGER);

INSERT INTO new_variables (id, name, formula, is_tax) SELECT id, name, formula, is_tax FROM variables;

INSERT INTO events (run_id, number, type, data, occurred_at)
SELECT runs.id, row_number() OVER (ORDER BY variables.rowid), 'variable_changed',
       json_object('id', variables.id, 'changes', json_object(
           'name', json_object('value', name, 'replaces', json_array()),
           'definition', json_object(
               'value', json_object('formula', formula, 'isTax', json(CASE WHEN is_tax THEN 'true' ELSE 'false' END)),
               'replaces', json_array()))),
       started_at
FROM variables, runs;

-- SQLite has no sha256: it is in database.go.
INSERT INTO images (hash, media_type, content)
SELECT sha256(content), media_type, content FROM product_images WHERE true
ON CONFLICT (hash) DO NOTHING;

CREATE TABLE new_ids (
    old_id INTEGER PRIMARY KEY,
    id     TEXT NOT NULL
) STRICT;

INSERT INTO new_ids (old_id, id)
SELECT id, lower(format('%s-%s-4%s-%s%s-%s', hex(randomblob(4)), hex(randomblob(2)), substr(hex(randomblob(2)), 2),
                        substr('89ab', 1 + (random() & 3), 1), substr(hex(randomblob(2)), 2), hex(randomblob(6))))
FROM products;

INSERT INTO new_products (id, created_at, name, search_name, barcode, cost_cents, formula, image_hash, quantity, moved, is_example)
SELECT new_ids.id, started_at - (SELECT max(id) FROM products) + products.id,
       name, search_name, barcode, cost_cents, formula, sha256(content), quantity, 0, is_example
FROM products
JOIN new_ids ON new_ids.old_id = products.id
LEFT JOIN product_images ON product_images.product_id = products.id
CROSS JOIN runs;

-- What a product does not have is not a change, so it is taken out. '$.-' is nothing.
INSERT INTO events (run_id, number, type, data, occurred_at)
SELECT runs.id, (SELECT count(*) FROM variables) + row_number() OVER (ORDER BY created_at), 'product_changed',
       json_object('id', new_products.id, 'createdAt', created_at, 'changes', json_remove(
           json_object(
               'name', json_object('value', name, 'replaces', json_array()),
               'barcode', json_object('value', barcode, 'replaces', json_array()),
               'price', json_object('value', json_object('costCents', cost_cents, 'formula', formula), 'replaces', json_array()),
               'image', json_object('value', image_hash, 'replaces', json_array()),
               'count', json_object('value', json_object('quantity', quantity, 'moved', 0), 'replaces', json_array())),
           iif(barcode IS NULL, '$.barcode', '$.-'),
           iif(image_hash IS NULL, '$.image', '$.-'),
           iif(quantity = 0, '$.count', '$.-'))),
       started_at
FROM new_products, runs
WHERE is_example = 0;

INSERT INTO field_versions (record_id, field, run_id, number)
SELECT json_extract(data, '$.id'), fields.key, run_id, number
FROM events, json_each(data, '$.changes') AS fields;

DROP TABLE new_ids;
DROP TABLE product_images;
DROP TABLE products;
DROP TABLE variables;
ALTER TABLE new_products RENAME TO products;
ALTER TABLE new_variables RENAME TO variables;

-- What was deleted leaves its name and its barcode free.
CREATE UNIQUE INDEX variables_name ON variables (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX products_barcode ON products (barcode) WHERE deleted_at IS NULL;
-- For the pages of the inventory and of what was deleted. SQLite only uses it for these very
-- expressions, so they are written the same in products.sql.
CREATE INDEX products_by_date ON products ((deleted_at IS NOT NULL), coalesce(deleted_at, created_at), id);
