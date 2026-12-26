-- Examples are made up to try the app, and are deleted together. Saving one makes it a
-- product like any other.
ALTER TABLE products ADD COLUMN is_example INTEGER NOT NULL DEFAULT 0 CHECK (is_example IN (0, 1));
