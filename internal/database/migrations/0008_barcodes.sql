-- What a scanner reads, as barcodes.Normalize writes it. Two products cannot share one.
ALTER TABLE products ADD COLUMN barcode TEXT CHECK (barcode <> '');
CREATE UNIQUE INDEX products_barcode ON products (barcode);
