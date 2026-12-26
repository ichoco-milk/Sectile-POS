-- Where the copies of the data go. It is a preference of this PC, so it has no events.
CREATE TABLE backup_folder (
    -- There is only one.
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    path          TEXT NOT NULL CHECK (path <> ''),
    -- The last copy that was made there. NULL until there is one.
    last_name     TEXT,
    last_at       INTEGER,
    -- The position of the last event in it. Those that came after are only in this PC.
    last_position INTEGER NOT NULL DEFAULT 0
) STRICT;
