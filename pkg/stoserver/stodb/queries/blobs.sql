-- name: GetBlob :one
SELECT * FROM blobs WHERE ref = ?;

-- name: ListBlobsFrom :many
SELECT * FROM blobs WHERE ref >= sqlc.arg(cursor) ORDER BY ref LIMIT sqlc.arg(page_size);

-- name: ListBlobsAfter :many
SELECT * FROM blobs WHERE ref > sqlc.arg(cursor) ORDER BY ref LIMIT sqlc.arg(page_size);

-- name: InsertBlob :exec
INSERT INTO blobs (ref, dek_id, volumes, pending_volumes, flags, size, size_on_disk, crc)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateBlob :exec
UPDATE blobs SET dek_id = ?, volumes = ?, pending_volumes = ?, flags = ?, size = ?, size_on_disk = ?, crc = ?
WHERE ref = ?;

-- name: DeleteBlob :exec
DELETE FROM blobs WHERE ref = ?;

-- name: AddPendingReplication :exec
INSERT INTO pending_replication (volume_id, ref) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: RemovePendingReplication :exec
DELETE FROM pending_replication WHERE volume_id = ? AND ref = ?;

-- name: ListPendingReplicationFrom :many
SELECT ref FROM pending_replication WHERE volume_id = ? AND ref >= sqlc.arg(cursor)
ORDER BY ref LIMIT sqlc.arg(page_size);

-- name: ListPendingReplicationAfter :many
SELECT ref FROM pending_replication WHERE volume_id = ? AND ref > sqlc.arg(cursor)
ORDER BY ref LIMIT sqlc.arg(page_size);

-- name: HasPendingReplication :one
SELECT CAST(EXISTS (SELECT 1 FROM pending_replication WHERE volume_id = ?) AS INTEGER);

-- name: CountBlobs :one
SELECT count(*) FROM blobs;

-- name: CountPendingReplication :one
SELECT count(*) FROM pending_replication;
