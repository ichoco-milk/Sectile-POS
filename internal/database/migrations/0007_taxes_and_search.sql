-- A tax is part of the price but not of what the shop earns.
ALTER TABLE variables ADD COLUMN is_tax INTEGER NOT NULL DEFAULT 0 CHECK (is_tax IN (0, 1));
UPDATE variables SET is_tax = 1 WHERE name = 'IVA';

-- The name as products.searchable writes it: in lower case and without accents, which
-- SQLite cannot do by itself.
ALTER TABLE products ADD COLUMN search_name TEXT NOT NULL DEFAULT '';
UPDATE products
SET search_name = lower(replace(replace(replace(replace(replace(replace(replace(
        replace(replace(replace(replace(replace(replace(replace(name,
        'á', 'a'), 'é', 'e'), 'í', 'i'), 'ó', 'o'), 'ú', 'u'), 'ü', 'u'), 'ñ', 'n'),
        'Á', 'A'), 'É', 'E'), 'Í', 'I'), 'Ó', 'O'), 'Ú', 'U'), 'Ü', 'U'), 'Ñ', 'N'));
