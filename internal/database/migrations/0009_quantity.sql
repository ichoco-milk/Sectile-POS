-- How many units there are. Those from before are counted when the user edits them.
ALTER TABLE products ADD COLUMN quantity INTEGER NOT NULL DEFAULT 0 CHECK (quantity >= 0);
