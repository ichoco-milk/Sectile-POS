-- AUTOINCREMENT: the ID of a deleted product is never given to another one.
CREATE TABLE products (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL CHECK (trim(name) <> '')
) STRICT;

-- Kept apart so that a product may have no image. SVG is left out because it can
-- carry scripts.
CREATE TABLE product_images (
    product_id INTEGER PRIMARY KEY REFERENCES products (id) ON DELETE CASCADE,
    media_type TEXT NOT NULL CHECK (media_type IN ('image/jpeg', 'image/png', 'image/webp')),
    content    BLOB NOT NULL
) STRICT;
