-- Money is in cents and percentages in basis points (21% = 2100): whole numbers, so
-- that no price ever suffers a floating point error.

-- The ID is a UUID, so that renaming a category touches no product.
CREATE TABLE categories (
    id        TEXT PRIMARY KEY,
    name      TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (trim(name) <> ''),
    markup_bp INTEGER NOT NULL CHECK (markup_bp >= 0)
) STRICT;

ALTER TABLE products ADD COLUMN category_id TEXT REFERENCES categories (id) ON DELETE SET NULL;
-- Before tax. NULL when it is unknown.
ALTER TABLE products ADD COLUMN cost_cents INTEGER CHECK (cost_cents >= 0);
ALTER TABLE products ADD COLUMN tax_bp INTEGER NOT NULL DEFAULT 2100 CHECK (tax_bp >= 0);
-- An exception to the markup of the category.
ALTER TABLE products ADD COLUMN markup_bp INTEGER CHECK (markup_bp >= 0);
-- Tax included. It replaces the calculated price.
ALTER TABLE products ADD COLUMN fixed_price_cents INTEGER
    CHECK (fixed_price_cents >= 0 AND (fixed_price_cents IS NULL OR markup_bp IS NULL));

CREATE INDEX products_by_category ON products (category_id);

-- Goes in the image's address, so that a new image is not mistaken for the old one.
ALTER TABLE product_images ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
