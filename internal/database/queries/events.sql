-- name: GetCurrentRun :one
SELECT id, CAST(coalesce((SELECT max(number) FROM events WHERE run_id = runs.id), 0) AS INTEGER) AS last_number
FROM runs WHERE is_current = 1;

-- name: CreateEvent :exec
INSERT INTO events (run_id, number, type, data, occurred_at) VALUES (?, ?, ?, ?, ?);

-- name: ListFieldChanges :many
-- What the current versions of each field of a record say, with those of the records that it was joined with.
SELECT field_versions.record_id, field_versions.field, events.run_id, events.number, events.occurred_at,
       CAST(change.value AS TEXT) AS change
FROM field_versions
JOIN events ON events.run_id = field_versions.run_id AND events.number = field_versions.number
JOIN json_each(events.data, '$.changes') AS change ON change.key = field_versions.field
WHERE field_versions.record_id IN (
    SELECT CAST(sqlc.arg(record_id) AS TEXT)
    UNION ALL
    SELECT record_id FROM joined_records
    WHERE root_id = (SELECT root_id FROM joined_records WHERE record_id = sqlc.arg(record_id))
);

-- name: ListFieldVersions :many
-- Those of several records, whose IDs come as a JSON list. Each one has also those of the records that it
-- was joined with.
SELECT CAST(asked.value AS TEXT) AS record_id, field, run_id, number
FROM json_each(CAST(sqlc.arg(record_ids) AS TEXT)) AS asked
JOIN field_versions ON field_versions.record_id IN (
    SELECT asked.value
    UNION ALL
    SELECT record_id FROM joined_records
    WHERE root_id = (SELECT root_id FROM joined_records WHERE record_id = asked.value)
)
ORDER BY run_id, number;

-- name: CreateFieldVersion :exec
INSERT INTO field_versions (record_id, field, run_id, number) VALUES (?, ?, ?, ?);

-- name: DeleteFieldVersion :execrows
-- It may be of another record than the one that changes, if they were joined.
DELETE FROM field_versions
WHERE record_id = (SELECT data ->> 'id' FROM events WHERE events.run_id = sqlc.arg(run_id) AND events.number = sqlc.arg(number))
  AND field = sqlc.arg(field) AND run_id = sqlc.arg(run_id) AND number = sqlc.arg(number);

-- name: SaveReplacedVersion :exec
INSERT INTO replaced_versions (run_id, number, field) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteReplacedVersion :execrows
DELETE FROM replaced_versions WHERE run_id = ? AND number = ? AND field = ?;

-- name: GetRoot :one
-- The ID that the tables have for a record. It is its own, unless it was joined with others.
SELECT CAST(coalesce((SELECT root_id FROM joined_records WHERE record_id = sqlc.arg(id)), sqlc.arg(id)) AS TEXT);

-- name: IsJoined :one
SELECT CAST(EXISTS (SELECT 1 FROM joined_records WHERE record_id = ?) AS BOOLEAN);

-- name: ReplaceRoot :exec
UPDATE joined_records SET root_id = sqlc.arg(new_id) WHERE root_id = sqlc.arg(old_id);

-- name: SaveJoinedRecord :exec
INSERT INTO joined_records (record_id, root_id) VALUES (?, ?) ON CONFLICT (record_id) DO UPDATE SET root_id = excluded.root_id;

-- name: ListRuns :many
-- With the number of the last event of each one, and that of the first one that was lost, or 0.
SELECT id,
       CAST(coalesce((SELECT max(number) FROM events WHERE run_id = runs.id), 0) AS INTEGER) AS last_number,
       CAST(coalesce((SELECT min(number) FROM events WHERE run_id = runs.id AND type = 'lost'), 0) AS INTEGER) AS first_lost
FROM runs;

-- name: GetRun :one
SELECT id, coalesce(device_id, '') AS device_id, started_at FROM runs WHERE id = ?;

-- name: ListRunDevices :many
-- Which PC each run is of.
SELECT id, CAST(coalesce(device_id, '') AS TEXT) AS device_id FROM runs;

-- name: CreateRun :exec
-- One of another PC.
INSERT INTO runs (id, device_id, started_at) VALUES (?, ?, ?);

-- name: GetLastNumber :one
-- It is 0 for a run without events, or that is not in this PC.
SELECT CAST(coalesce(max(number), 0) AS INTEGER) FROM events WHERE run_id = ?;

-- name: HasEvent :one
SELECT CAST(EXISTS (SELECT 1 FROM events WHERE run_id = ? AND number = ? AND type <> 'lost') AS BOOLEAN);

-- name: IsEventApplied :one
-- Whether the tables have what it says.
SELECT CAST(
    EXISTS (SELECT 1 FROM events WHERE events.run_id = sqlc.arg(run_id) AND events.number = sqlc.arg(number))
    AND NOT EXISTS (SELECT 1 FROM missing_events AS missing WHERE missing.run_id = sqlc.arg(run_id) AND missing.number = sqlc.arg(number))
AS BOOLEAN);

-- name: ReplaceLostEvent :execrows
UPDATE events SET type = ?, data = ?, occurred_at = ? WHERE run_id = ? AND number = ? AND type = 'lost';

-- name: GetLastPosition :one
SELECT CAST(coalesce(max(position), 0) AS INTEGER) FROM events;

-- name: GetPosition :one
SELECT position FROM events WHERE run_id = ? AND number = ?;

-- name: ListEventsAfter :many
SELECT * FROM events WHERE position > sqlc.arg(position) ORDER BY position LIMIT sqlc.arg(count);

-- name: CreateUnappliedEvent :exec
INSERT INTO unapplied_events (run_id, number, problem, schema_version, is_waiting) VALUES (?, ?, ?, ?, ?);

-- name: ListUnappliedEvents :many
SELECT run_id, number FROM unapplied_events ORDER BY run_id, number;

-- name: ListWaitingEvents :many
-- The CROSS makes it go through these few, instead of through all the events.
SELECT events.* FROM unapplied_events CROSS JOIN events USING (run_id, number) WHERE is_waiting = 1 ORDER BY position;

-- name: DeleteUnappliedEvent :exec
DELETE FROM unapplied_events WHERE run_id = ? AND number = ?;

-- name: HasEventsOfOtherType :one
SELECT CAST(EXISTS (SELECT 1 FROM events WHERE type <> ?) AS BOOLEAN);

-- name: CountUnappliedEvents :one
-- Those that the app with that schema could not apply whole.
SELECT count(*) FROM unapplied_events WHERE schema_version = ?;

-- name: CountEventsToTryAgain :one
-- Those that the app could not apply whole when it had another schema.
SELECT count(*) FROM unapplied_events WHERE schema_version <> ?;
