-- Lets several PCs share the data. Each one receives the events of the others, and makes its tables
-- from all of them. So what is in the tables cannot depend on the order in which they arrive.

-- Whose events are those of a run. It is NULL in the runs from before the PCs had an ID, until the
-- database is opened.
ALTER TABLE runs ADD COLUMN device_id TEXT CHECK (device_id <> '');
-- The one that this PC is writing.
ALTER TABLE runs ADD COLUMN is_current INTEGER NOT NULL DEFAULT 0 CHECK (is_current IN (0, 1));
CREATE UNIQUE INDEX runs_current ON runs (is_current) WHERE is_current = 1;

-- The events that the app could not apply, or not whole, such as those of a newer version. The other PCs
-- get them from here all the same.
CREATE TABLE unapplied_events (
    run_id         TEXT NOT NULL,
    number         INTEGER NOT NULL,
    -- For developers.
    problem        TEXT NOT NULL,
    -- That of the app that could not. With any other one the tables are made again, because it may
    -- understand them: see internal/rebuild. It is 0 to ask for that at once.
    schema_version INTEGER NOT NULL,
    -- Whether it may only need another event that is not here. An event arrives after those that it needs, but
    -- a damaged database can lose some.
    is_waiting     INTEGER NOT NULL CHECK (is_waiting IN (0, 1)),
    PRIMARY KEY (run_id, number),
    FOREIGN KEY (run_id, number) REFERENCES events (run_id, number)
) STRICT, WITHOUT ROWID;

-- What the tables lack for now, because the database was damaged. One of the type lost only holds the place of
-- another one, which could not be read and that another PC may still have.
CREATE VIEW missing_events AS
SELECT run_id, number FROM events WHERE type = 'lost'
UNION ALL
SELECT run_id, number FROM unapplied_events WHERE schema_version = 0 OR is_waiting = 1;
CREATE INDEX events_lost ON events (run_id, number) WHERE type = 'lost';

-- The versions of fields that another event already replaced, although the one that gave them is still to come. An event
-- arrives after those that it replaces, but not if a damaged database lost some without knowing which ones.
CREATE TABLE replaced_versions (
    run_id TEXT NOT NULL,
    number INTEGER NOT NULL,
    field  TEXT NOT NULL,
    PRIMARY KEY (run_id, number, field)
) STRICT, WITHOUT ROWID;

-- What every database starts with is not something that a user did, so it has no events. With them, a
-- new PC would bring its IVA to the others as if somebody had just changed it.
CREATE TABLE starting_event AS
SELECT run_id, number FROM events
WHERE (SELECT count(*) FROM events) = 1
  AND data = '{"id":"22658498-38f9-4260-bb32-3b900a37b75c","changes":{"name":{"value":"IVA","replaces":[]},"definition":{"value":{"formula":"+2100bp","isTax":true},"replaces":[]}}}';
DROP TRIGGER events_are_not_deleted;
DELETE FROM field_versions WHERE (run_id, number) IN (SELECT run_id, number FROM starting_event);
DELETE FROM events WHERE (run_id, number) IN (SELECT run_id, number FROM starting_event);
CREATE TRIGGER events_are_not_deleted BEFORE DELETE ON events
BEGIN SELECT raise(ABORT, 'events are not deleted'); END;
DROP TABLE starting_event;

-- How many units came in and, below 0, went out of each product since it exists, adding what every
-- event says. It is apart from the products because a sale can have one that is not in this PC: an
-- example of another one or, after restoring an old copy, one that was created later.
CREATE TABLE stock_moves (
    product_id TEXT PRIMARY KEY,
    units      INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
INSERT INTO stock_moves (product_id, units)
SELECT product_id, sum(units)
FROM (
    SELECT data ->> 'id' AS product_id, data ->> 'moved' AS units FROM events
    WHERE type = 'product_changed' AND data ->> 'moved' IS NOT NULL
    UNION ALL
    SELECT product_id, iif(cancelled_at IS NULL, -quantity, 0) FROM sale_items JOIN sales ON sales.id = sale_id
    WHERE is_example = 0
)
GROUP BY product_id;

-- What an example had sold together with other products was forgotten when it became one of them. The sale
-- does say it, so in another PC the product would have less than here. No PC has these events yet, so
-- this is the last time that one can change: the one that created the product says what was forgotten.
DROP TRIGGER events_do_not_change;
UPDATE events SET data = json_set(data, '$.moved', products.moved - stock_moves.units)
FROM products JOIN stock_moves ON stock_moves.product_id = products.id
WHERE products.is_example = 0 AND products.moved <> stock_moves.units
  AND products.id = events.data ->> 'id' AND events.type = 'product_changed' AND events.data ->> 'createdAt' IS NOT NULL;
CREATE TRIGGER events_do_not_change BEFORE UPDATE ON events WHEN old.type <> 'lost'
BEGIN SELECT raise(ABORT, 'events do not change'); END;
UPDATE stock_moves SET units = products.moved FROM products WHERE products.id = product_id AND is_example = 0;
ALTER TABLE products DROP COLUMN moved;

-- Two PCs can use the same barcode, or the same name for a variable, without knowing. Each one is right
-- on its own, so both are kept.
DROP INDEX variables_name;
DROP INDEX products_barcode;
CREATE INDEX products_barcode ON products (barcode) WHERE deleted_at IS NULL;

-- The PCs that share the data, or did. It comes from the events, like the products.
CREATE TABLE devices (
    -- The public key that it proves to have each time that it connects.
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL CHECK (trim(name) <> ''),
    -- What its tickets start with.
    letter   TEXT NOT NULL CHECK (letter <> '' AND letter NOT GLOB '*[^A-Z]*'),
    added_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

-- Which PCs are in each network, and the events that put them there. One that is let in again stays, even if
-- another PC was taking it out without knowing. The CROSS makes it start from the PCs, which are few, and not from the
-- fields of all the products.
CREATE VIEW members AS
SELECT CAST(events.data ->> '$.changes.network.value' AS TEXT) AS network_id, devices.id AS device_id, events.run_id, events.number
FROM devices
CROSS JOIN field_versions ON field_versions.record_id = devices.id AND field_versions.field = 'network'
JOIN events ON events.run_id = field_versions.run_id AND events.number = field_versions.number;

-- What puts this PC in a network. The rest of this file is only for this PC, so it has no events.
CREATE TABLE memberships (
    -- That of this PC. After restoring the copy of another one there is a row that is not its own.
    device_id  TEXT PRIMARY KEY,
    network_id TEXT NOT NULL CHECK (network_id <> ''),
    -- The event that put it there, as "run ID:number". Until it arrives, those that there are cannot tell that this PC
    -- was taken out.
    since      TEXT NOT NULL,
    -- That of this PC until that event arrives.
    letter     TEXT NOT NULL,
    -- A JSON list that tells who let it in, who let that one in, and so on. A PC that does not know this
    -- one yet looks there for one that it does.
    admissions TEXT NOT NULL CHECK (json_valid(admissions)),
    -- Whether a PC of the network said that this one was taken out of it.
    is_out     INTEGER NOT NULL DEFAULT 0 CHECK (is_out IN (0, 1))
) STRICT, WITHOUT ROWID;

CREATE TABLE peers (
    -- That of another PC.
    device_id       TEXT PRIMARY KEY,
    -- Where it was the last time, as in 192.168.1.10:43761. It is empty if that is unknown.
    address         TEXT NOT NULL DEFAULT '',
    last_seen_at    INTEGER,
    -- What it said about itself then, in JSON.
    info            TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(info)),
    -- It has all the events up to this position.
    synced_position INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;
