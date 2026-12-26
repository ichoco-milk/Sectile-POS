-- A product has one formula for its price instead of a category, a tax, a markup and a
-- fixed price. Categories become variables that the formulas use.
--
-- Formulas are stored as internal/formula encodes them: "+cost +{variable ID} +2100bp",
-- with percentages in basis points and amounts in cents, as in "+150000c".
CREATE TABLE variables (
    id      TEXT PRIMARY KEY,
    name    TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (name <> ''),
    formula TEXT NOT NULL CHECK (formula <> '')
) STRICT;

INSERT INTO variables (id, name, formula) VALUES ('22658498-38f9-4260-bb32-3b900a37b75c', 'IVA', '+2100bp');

-- The name of a variable is a single word. A category whose name cannot become one, or
-- would repeat another, gets a number at the end or a name of its own.
INSERT INTO variables (id, name, formula)
WITH words AS (
    SELECT id, rowid AS number, markup_bp,
           replace(replace(trim(name), ' ', '_'), '-', '_') COLLATE NOCASE AS word
    FROM categories
)
SELECT id,
       CASE
           WHEN word GLOB '*[^a-zA-Z0-9_áéíóúüñÁÉÍÓÚÜÑ]*' OR word GLOB '[0-9]*' THEN 'VARIABLE_' || number
           WHEN word IN ('COSTO', 'IVA') OR (SELECT count(*) FROM words AS other WHERE other.word = words.word) > 1
               THEN word || '_' || number
           ELSE word
       END,
       '+' || markup_bp || 'bp'
FROM words;

-- The table is made again, because SQLite cannot drop a column with a foreign key. The
-- images go first: dropping the products would delete them too.
CREATE TABLE new_products (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL CHECK (trim(name) <> ''),
    -- NULL when it is unknown.
    cost_cents INTEGER CHECK (cost_cents >= 0),
    -- NULL in the products from before there were prices.
    formula    TEXT CHECK (formula <> '')
) STRICT;

INSERT INTO new_products (id, name, cost_cents, formula)
WITH priced AS (
    SELECT *, CASE tax_bp WHEN 2100 THEN '+{22658498-38f9-4260-bb32-3b900a37b75c}' ELSE '+' || tax_bp || 'bp' END AS tax FROM products
)
SELECT id, name, cost_cents,
       CASE
           WHEN fixed_price_cents IS NOT NULL THEN '+' || fixed_price_cents || 'c'
           WHEN markup_bp IS NOT NULL THEN '+cost +' || markup_bp || 'bp ' || tax
           WHEN category_id IS NOT NULL THEN '+cost +{' || category_id || '} ' || tax
       END
FROM priced;

CREATE TABLE new_product_images (
    product_id INTEGER PRIMARY KEY REFERENCES new_products (id) ON DELETE CASCADE,
    media_type TEXT NOT NULL CHECK (media_type IN ('image/jpeg', 'image/png', 'image/webp')),
    content    BLOB NOT NULL,
    -- Goes in the image's address, so that a new image is not mistaken for the old one.
    version    INTEGER NOT NULL DEFAULT 1
) STRICT;

INSERT INTO new_product_images (product_id, media_type, content, version)
SELECT product_id, media_type, content, version FROM product_images;

-- Keeps the promise that the ID of a deleted product is never given to another one.
DELETE FROM sqlite_sequence WHERE name = 'new_products';
INSERT INTO sqlite_sequence (name, seq) SELECT 'new_products', seq FROM sqlite_sequence WHERE name = 'products';

DROP TABLE product_images;
DROP TABLE products;
DROP TABLE categories;
ALTER TABLE new_products RENAME TO products;
ALTER TABLE new_product_images RENAME TO product_images;

-- Finds the products of a formula when a variable of it is deleted.
CREATE INDEX products_by_formula ON products (formula);
