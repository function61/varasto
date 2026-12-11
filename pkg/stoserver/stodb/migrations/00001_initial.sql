-- SQL body for Goose migration 1. Its Go wrapper seeds fresh installs in the same transaction.
CREATE TABLE config (
    key TEXT PRIMARY KEY NOT NULL,
    value TEXT NOT NULL
) STRICT, WITHOUT ROWID;

-- Only the blob metadata is stored here; the encrypted payload stays in the volumes.
-- Volume lists are packed unsigned varints, in their original order.
CREATE TABLE blobs (
    ref BLOB PRIMARY KEY CHECK (length(ref) = 32),
    dek_id TEXT NOT NULL,
    volumes BLOB,
    pending_volumes BLOB,
    flags INTEGER NOT NULL CHECK (flags BETWEEN 0 AND 3),
    size INTEGER NOT NULL,
    size_on_disk INTEGER NOT NULL,
    crc BLOB
) STRICT, WITHOUT ROWID;

-- A sparse index, maintained atomically with the blob row. Keeping volume first
-- permits discovery by volume and hash without an index over every blob.
CREATE TABLE pending_replication (
    volume_id INTEGER NOT NULL,
    ref BLOB NOT NULL CHECK (length(ref) = 32),
    PRIMARY KEY (volume_id, ref)
) STRICT, WITHOUT ROWID;

CREATE TABLE nodes (
    id TEXT PRIMARY KEY NOT NULL,
    addr TEXT NOT NULL,
    name TEXT NOT NULL,
    tls_cert TEXT NOT NULL,
    smart_backend TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE clients (
    id TEXT PRIMARY KEY NOT NULL,
    created TEXT NOT NULL,
    auth_token TEXT NOT NULL,
    name TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE key_encryption_keys (
    id TEXT PRIMARY KEY NOT NULL,
    kind TEXT NOT NULL,
    bits INTEGER NOT NULL,
    created TEXT NOT NULL,
    label TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    public_key TEXT NOT NULL,
    private_key TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE replication_policies (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    desired_volumes_present INTEGER NOT NULL CHECK (desired_volumes_present IN (FALSE, TRUE)),
    min_zones INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE replication_policy_volumes (
    policy_id TEXT NOT NULL REFERENCES replication_policies (id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    volume_id INTEGER NOT NULL,
    PRIMARY KEY (policy_id, position)
) STRICT, WITHOUT ROWID;
CREATE INDEX replication_policy_volumes_by_volume ON replication_policy_volumes (volume_id, policy_id);

CREATE TABLE volumes (
    id INTEGER PRIMARY KEY,
    uuid TEXT NOT NULL,
    label TEXT NOT NULL,
    description TEXT NOT NULL,
    notes TEXT NOT NULL,
    serial_number TEXT NOT NULL,
    technology TEXT NOT NULL,
    smart_id TEXT NOT NULL,
    smart_report_json TEXT CHECK (json_type(smart_report_json) = 'object'),
    zone TEXT NOT NULL,
    enclosure TEXT NOT NULL,
    enclosure_slot INTEGER NOT NULL,
    manufactured TEXT NOT NULL,
    warranty_ends TEXT NOT NULL,
    quota INTEGER NOT NULL,
    blob_size_total INTEGER NOT NULL,
    blob_count INTEGER NOT NULL,
    decommissioned TEXT,
    decommission_reason TEXT NOT NULL
) STRICT;

CREATE TABLE volume_mounts (
    id TEXT PRIMARY KEY NOT NULL,
    volume INTEGER NOT NULL,
    node TEXT NOT NULL,
    driver TEXT NOT NULL,
    driver_opts TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE integrity_verification_jobs (
    id TEXT PRIMARY KEY NOT NULL,
    started TEXT NOT NULL,
    completed TEXT NOT NULL,
    sample_specification TEXT,
    volume_id INTEGER NOT NULL,
    last_completed_blob_ref BLOB,
    -- Big-endian uint64 values, as with collections.global_version.
    bytes_scanned BLOB NOT NULL CHECK (length(bytes_scanned) = 8),
    bytes_skipped BLOB NOT NULL CHECK (length(bytes_skipped) = 8),
    errors_found INTEGER NOT NULL,
    report TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE scheduled_jobs (
    id TEXT PRIMARY KEY NOT NULL,
    kind TEXT NOT NULL,
    description TEXT NOT NULL,
    schedule TEXT NOT NULL,
    enabled INTEGER NOT NULL CHECK (enabled IN (FALSE, TRUE)),
    next_run TEXT NOT NULL,
    last_run_started TEXT,
    last_run_finished TEXT,
    last_run_error TEXT,
    CHECK ((last_run_started IS NULL) = (last_run_finished IS NULL)
        AND (last_run_started IS NULL) = (last_run_error IS NULL))
) STRICT, WITHOUT ROWID;

CREATE TABLE directories (
    id TEXT PRIMARY KEY NOT NULL,
    created TEXT NOT NULL,
    meta_collection TEXT NOT NULL,
    parent TEXT,
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    sensitivity INTEGER NOT NULL,
    replication_policy TEXT NOT NULL,
    legacy_metadata_json TEXT CHECK (json_type(legacy_metadata_json) = 'object'),
    legacy_description TEXT NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX directories_by_parent ON directories (parent, id) WHERE parent IS NOT NULL;

CREATE TABLE collections (
    id TEXT PRIMARY KEY NOT NULL,
    created TEXT NOT NULL,
    directory TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    sensitivity INTEGER NOT NULL,
    replication_policy TEXT NOT NULL,
    head TEXT NOT NULL,
    encryption_keys_present INTEGER NOT NULL CHECK (encryption_keys_present IN (FALSE, TRUE)),
    changesets_present INTEGER NOT NULL CHECK (changesets_present IN (FALSE, TRUE)),
    metadata_json TEXT CHECK (json_type(metadata_json) = 'object'),
    rating INTEGER NOT NULL,
    tags_json TEXT CHECK (json_type(tags_json) = 'array'),
    -- Big endian to preserve the entire unsigned cursor range and its sort order.
    global_version BLOB NOT NULL CHECK (length(global_version) = 8)
) STRICT, WITHOUT ROWID;
CREATE INDEX collections_by_directory ON collections (directory, id);
CREATE INDEX collections_by_version ON collections (global_version, id);

CREATE TABLE collection_deks (
    collection_id TEXT NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    dek_id TEXT NOT NULL,
    slots_json TEXT CHECK (json_type(slots_json) = 'array'),
    PRIMARY KEY (collection_id, position)
) STRICT, WITHOUT ROWID;
CREATE INDEX collections_by_dek ON collection_deks (dek_id, collection_id);

CREATE TABLE collection_changesets (
    collection_id TEXT NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    id TEXT NOT NULL,
    parent TEXT NOT NULL,
    created TEXT NOT NULL,
    files_created_json TEXT CHECK (json_type(files_created_json) = 'array'),
    files_updated_json TEXT CHECK (json_type(files_updated_json) = 'array'),
    files_deleted_json TEXT CHECK (json_type(files_deleted_json) = 'array'),
    PRIMARY KEY (collection_id, position)
) STRICT, WITHOUT ROWID;
