-- name: ListMembers :many
-- The letters only decide between those that got in at once, as the first two.
SELECT * FROM devices WHERE id IN (SELECT device_id FROM members WHERE network_id = ?)
ORDER BY added_at, length(letter), letter, id;

-- name: ListDevices :many
-- Also those that are out of the network.
SELECT * FROM devices ORDER BY added_at, length(letter), letter, id;

-- name: GetDevice :one
SELECT * FROM devices WHERE id = ?;

-- name: SaveDevice :exec
INSERT INTO devices (id, name, letter, added_at) VALUES (?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, letter = excluded.letter, added_at = excluded.added_at;

-- name: ListMemberVersions :many
-- The events that put a PC in a network. It is not there if there are none.
SELECT run_id, number FROM members WHERE network_id = ? AND device_id = ? ORDER BY run_id, number;

-- name: IsMember :one
-- Of any network.
SELECT CAST(EXISTS (SELECT 1 FROM members WHERE device_id = ?) AS BOOLEAN);

-- name: MayLackDevices :one
-- Whether what says that there is another one may be missing, because the database was damaged. There is always another
-- PC in a network, at least until it is taken out.
SELECT CAST(
    EXISTS (SELECT 1 FROM missing_events) OR NOT EXISTS (SELECT 1 FROM devices WHERE id <> sqlc.arg(this_id))
AS BOOLEAN);

-- name: GetTicketLetter :one
-- That of this PC, which keeps it when it leaves the network.
SELECT CAST(coalesce(
    (SELECT letter FROM devices WHERE id = runs.device_id),
    (SELECT letter FROM memberships WHERE memberships.device_id = runs.device_id),
    'A') AS TEXT)
FROM runs WHERE is_current = 1;

-- name: GetMembership :one
SELECT * FROM memberships WHERE device_id = ?;

-- name: SaveMembership :exec
INSERT INTO memberships (device_id, network_id, since, letter, admissions) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (device_id) DO UPDATE SET
    network_id = excluded.network_id, since = excluded.since, letter = excluded.letter, admissions = excluded.admissions, is_out = 0;

-- name: EndMembership :exec
UPDATE memberships SET is_out = 1 WHERE device_id = ? AND since = ?;

-- name: DeleteMembership :exec
DELETE FROM memberships WHERE device_id = ?;

-- name: ListPeers :many
SELECT * FROM peers;

-- name: SavePeer :exec
-- What it already has does not change.
INSERT INTO peers (device_id, address, last_seen_at, info) VALUES (?, ?, ?, ?)
ON CONFLICT (device_id) DO UPDATE SET
    address = excluded.address, last_seen_at = excluded.last_seen_at, info = excluded.info;

-- name: SavePeerLastSeen :exec
UPDATE peers SET last_seen_at = ? WHERE device_id = ?;

-- name: SaveSyncedPosition :exec
UPDATE peers SET synced_position = ? WHERE device_id = ?;

-- name: CountUnsharedEvents :one
-- Those that no other PC of the network has.
SELECT count(*) FROM events WHERE position > (
    SELECT coalesce(max(synced_position), 0) FROM peers
    WHERE device_id IN (SELECT device_id FROM members WHERE network_id = ?)
);
