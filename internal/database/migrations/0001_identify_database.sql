-- Marks the file as a POS database ("POS1"), so another program's SQLite file is
-- never migrated by mistake. Must match applicationID in database.go.
PRAGMA application_id = 0x504F5331;
