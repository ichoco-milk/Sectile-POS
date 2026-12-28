-- The receipts are made of components, which the user adds, repeats and takes out. So a new kind of component needs no new
-- column. What there was of the design before this starts again.
DROP TABLE receipt_settings;

-- There is only one, which is the same in every PC.
CREATE TABLE receipt_design (
    id     INTEGER PRIMARY KEY CHECK (id = 1),
    -- JSON, as internal/receipts writes it. It is empty until somebody changes it.
    design TEXT NOT NULL
) STRICT;
INSERT INTO receipt_design VALUES (1, '');

-- The images that the components show. One never changes, and stays although no component shows it.
CREATE TABLE receipt_images (
    id      TEXT PRIMARY KEY,
    -- A JPEG, PNG or WebP image.
    content BLOB NOT NULL
) STRICT, WITHOUT ROWID;
