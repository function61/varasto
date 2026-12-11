-- name: GetConfig :one
SELECT value FROM config WHERE key = ?;
-- name: PutConfig :exec
INSERT INTO config (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: GetNode :one
SELECT * FROM nodes WHERE id = ?;
-- name: PutNode :exec
INSERT INTO nodes (id, addr, name, tls_cert, smart_backend) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET addr = excluded.addr, name = excluded.name,
    tls_cert = excluded.tls_cert, smart_backend = excluded.smart_backend;
-- name: DeleteNode :execresult
DELETE FROM nodes WHERE id = ?;
-- name: ListNodes :many
SELECT * FROM nodes WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: GetClient :one
SELECT * FROM clients WHERE id = ?;
-- name: PutClient :exec
INSERT INTO clients (id, created, auth_token, name) VALUES (?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET created = excluded.created, auth_token = excluded.auth_token, name = excluded.name;
-- name: DeleteClient :execresult
DELETE FROM clients WHERE id = ?;
-- name: ListClients :many
SELECT * FROM clients WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: GetKeyEncryptionKey :one
SELECT * FROM key_encryption_keys WHERE id = ?;
-- name: PutKeyEncryptionKey :exec
INSERT INTO key_encryption_keys (id, kind, bits, created, label, fingerprint, public_key, private_key)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, bits = excluded.bits, created = excluded.created,
    label = excluded.label, fingerprint = excluded.fingerprint, public_key = excluded.public_key,
    private_key = excluded.private_key;
-- name: DeleteKeyEncryptionKey :execresult
DELETE FROM key_encryption_keys WHERE id = ?;
-- name: ListKeyEncryptionKeys :many
SELECT * FROM key_encryption_keys WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: GetReplicationPolicy :one
SELECT * FROM replication_policies WHERE id = ?;
-- name: PutReplicationPolicy :exec
INSERT INTO replication_policies (id, name, desired_volumes_present, min_zones) VALUES (?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, desired_volumes_present = excluded.desired_volumes_present,
    min_zones = excluded.min_zones;
-- name: DeleteReplicationPolicy :execresult
DELETE FROM replication_policies WHERE id = ?;
-- name: ListReplicationPolicies :many
SELECT * FROM replication_policies WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: ClearReplicationPolicyVolumes :exec
DELETE FROM replication_policy_volumes WHERE policy_id = ?;

-- name: AddReplicationPolicyVolume :exec
INSERT INTO replication_policy_volumes (policy_id, position, volume_id) VALUES (?, ?, ?);

-- name: ListReplicationPolicyVolumes :many
SELECT volume_id FROM replication_policy_volumes WHERE policy_id = ? ORDER BY position;

-- name: FirstReplicationPolicyNameForVolume :one
SELECT p.name FROM replication_policy_volumes AS pv
JOIN replication_policies AS p ON p.id = pv.policy_id
WHERE pv.volume_id = ?
ORDER BY pv.policy_id LIMIT 1;

-- name: GetVolume :one
SELECT * FROM volumes WHERE id = ?;
-- name: PutVolume :exec
INSERT INTO volumes (
    id, uuid, label, description, notes, serial_number, technology, smart_id, smart_report_json, zone,
    enclosure, enclosure_slot, manufactured, warranty_ends, quota, blob_size_total, blob_count,
    decommissioned, decommission_reason
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET uuid = excluded.uuid, label = excluded.label, description = excluded.description,
    notes = excluded.notes, serial_number = excluded.serial_number, technology = excluded.technology,
    smart_id = excluded.smart_id, smart_report_json = excluded.smart_report_json, zone = excluded.zone,
    enclosure = excluded.enclosure, enclosure_slot = excluded.enclosure_slot, manufactured = excluded.manufactured,
    warranty_ends = excluded.warranty_ends, quota = excluded.quota, blob_size_total = excluded.blob_size_total,
    blob_count = excluded.blob_count, decommissioned = excluded.decommissioned,
    decommission_reason = excluded.decommission_reason;
-- name: DeleteVolume :execresult
DELETE FROM volumes WHERE id = ?;
-- name: ListVolumes :many
SELECT * FROM volumes WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: GetVolumeMount :one
SELECT * FROM volume_mounts WHERE id = ?;
-- name: PutVolumeMount :exec
INSERT INTO volume_mounts (id, volume, node, driver, driver_opts) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET volume = excluded.volume, node = excluded.node,
    driver = excluded.driver, driver_opts = excluded.driver_opts;
-- name: DeleteVolumeMount :execresult
DELETE FROM volume_mounts WHERE id = ?;
-- name: ListVolumeMounts :many
SELECT * FROM volume_mounts WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: GetIntegrityVerificationJob :one
SELECT * FROM integrity_verification_jobs WHERE id = ?;
-- name: PutIntegrityVerificationJob :exec
INSERT INTO integrity_verification_jobs (
    id, started, completed, sample_specification, volume_id, last_completed_blob_ref,
    bytes_scanned, bytes_skipped, errors_found, report, issues_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?)
ON CONFLICT (id) DO UPDATE SET started = excluded.started, completed = excluded.completed,
    sample_specification = excluded.sample_specification, volume_id = excluded.volume_id,
    last_completed_blob_ref = excluded.last_completed_blob_ref, bytes_scanned = excluded.bytes_scanned,
    bytes_skipped = excluded.bytes_skipped, errors_found = excluded.errors_found,
    report = excluded.report, issues_json = excluded.issues_json;
-- name: DeleteIntegrityVerificationJob :execresult
DELETE FROM integrity_verification_jobs WHERE id = ?;
-- name: ListIntegrityVerificationJobs :many
SELECT * FROM integrity_verification_jobs WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: GetScheduledJob :one
SELECT * FROM scheduled_jobs WHERE id = ?;
-- name: PutScheduledJob :exec
INSERT INTO scheduled_jobs (
    id, kind, description, schedule, enabled, next_run, last_run_started, last_run_finished, last_run_error
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, description = excluded.description,
    schedule = excluded.schedule, enabled = excluded.enabled, next_run = excluded.next_run,
    last_run_started = excluded.last_run_started, last_run_finished = excluded.last_run_finished,
    last_run_error = excluded.last_run_error;
-- name: DeleteScheduledJob :execresult
DELETE FROM scheduled_jobs WHERE id = ?;
-- name: ListScheduledJobs :many
SELECT * FROM scheduled_jobs WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: GetDirectory :one
SELECT * FROM directories WHERE id = ?;
-- name: PutDirectory :exec
INSERT INTO directories (
    id, created, meta_collection, parent, name, type, sensitivity, replication_policy, legacy_metadata_json, legacy_description
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET created = excluded.created, meta_collection = excluded.meta_collection,
    parent = excluded.parent, name = excluded.name, type = excluded.type, sensitivity = excluded.sensitivity,
    replication_policy = excluded.replication_policy, legacy_metadata_json = excluded.legacy_metadata_json,
    legacy_description = excluded.legacy_description;
-- name: DeleteDirectory :execresult
DELETE FROM directories WHERE id = ?;
-- name: ListDirectories :many
SELECT * FROM directories WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);
-- name: ListSubdirectories :many
SELECT * FROM directories WHERE parent = sqlc.arg(parent) AND id > sqlc.arg(cursor)
ORDER BY id LIMIT sqlc.arg(page_size);
-- name: DirectoryNameExists :one
SELECT CAST(EXISTS (SELECT 1 FROM directories WHERE parent = ? AND name = ? AND id > '') AS INTEGER);

-- name: GetCollection :one
SELECT * FROM collections WHERE id = ?;
-- name: GetCollectionReplicationPolicyID :one
SELECT replication_policy FROM collections WHERE id = ?;
-- name: PutCollection :exec
INSERT INTO collections (
    id, created, directory, name, description, sensitivity, replication_policy, head,
    encryption_keys_present, changesets_present, metadata_json, rating, tags_json, global_version
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET created = excluded.created, directory = excluded.directory, name = excluded.name,
    description = excluded.description, sensitivity = excluded.sensitivity, replication_policy = excluded.replication_policy,
    head = excluded.head, encryption_keys_present = excluded.encryption_keys_present,
    changesets_present = excluded.changesets_present,
    metadata_json = excluded.metadata_json, rating = excluded.rating, tags_json = excluded.tags_json,
    global_version = excluded.global_version;
-- name: DeleteCollection :execresult
DELETE FROM collections WHERE id = ?;
-- name: ListCollections :many
SELECT * FROM collections WHERE id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);
-- name: SearchCollectionNames :many
SELECT id, name FROM collections
WHERE id > sqlc.arg(cursor)
    AND instr(lower(name), lower(sqlc.arg(query))) > 0
ORDER BY id LIMIT sqlc.arg(page_size);
-- name: CollectionsInDirectory :many
SELECT * FROM collections WHERE directory = ? AND id > sqlc.arg(cursor) ORDER BY id LIMIT sqlc.arg(page_size);
-- name: CollectionNameExists :one
SELECT CAST(EXISTS (SELECT 1 FROM collections WHERE directory = ? AND name = ? AND id > '') AS INTEGER);
-- name: CollectionChangesAfter :many
SELECT global_version, id FROM collections WHERE global_version > sqlc.arg(cursor)
ORDER BY global_version, id LIMIT sqlc.arg(page_size);

-- name: TrimCollectionDEKs :exec
DELETE FROM collection_deks WHERE collection_id = ? AND position >= sqlc.arg(keep);
-- name: PutCollectionDEK :exec
INSERT INTO collection_deks (collection_id, position, dek_id, slots_json) VALUES (?, ?, ?, ?)
ON CONFLICT (collection_id, position) DO UPDATE SET dek_id = excluded.dek_id, slots_json = excluded.slots_json
WHERE collection_deks.dek_id IS NOT excluded.dek_id OR collection_deks.slots_json IS NOT excluded.slots_json;
-- name: ListCollectionDEKs :many
SELECT * FROM collection_deks WHERE collection_id = ? ORDER BY position;
-- name: GetCollectionDEK :one
SELECT * FROM collection_deks WHERE collection_id = ? AND dek_id = ? ORDER BY position LIMIT 1;
-- name: CollectionsWithDEK :many
SELECT DISTINCT collection_id FROM collection_deks WHERE dek_id = ? AND collection_id > sqlc.arg(cursor)
ORDER BY collection_id LIMIT sqlc.arg(page_size);

-- name: ClearCollectionChangesets :exec
DELETE FROM collection_changesets WHERE collection_id = ?;

-- name: AddCollectionChangeset :exec
INSERT INTO collection_changesets (
    collection_id, position, id, parent, created, files_created_json, files_updated_json, files_deleted_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListCollectionChangesets :many
SELECT * FROM collection_changesets WHERE collection_id = ? ORDER BY position;

-- name: CheckDatabase :many
SELECT CAST(quick_check AS TEXT) FROM pragma_quick_check;

-- name: ApplicationID :one
SELECT application_id FROM pragma_application_id;
