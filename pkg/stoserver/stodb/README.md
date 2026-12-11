# Metadata storage

Goose migration 1 runs `migrations/00001_initial.sql` and seeds fresh server
databases in the same transaction. sqlc reads that same migration to learn
the schema. The offline Bolt converter skips seeding and publishes the database
only after importing and validating the legacy data. The server writes the
initial client configuration once, after commit. If that write fails, configure
the client manually or start over with a new database if this is a fresh install.

Add subsequent forward-only SQL migrations to `migrations/` with a
`-- +goose Up` directive. Goose discovers them automatically.

All application SQLite queries are in `queries/`. Regenerate the Go wrappers
from the repository root with `sqlc generate -f pkg/stoserver/stodb/sqlc.yaml`.

Metadata scalars are stored in typed columns. Timestamps use RFC 3339 text with
nanosecond precision; unsigned 64-bit counters and cursors use 8-byte big-endian
values. Changesets, collection key envelopes, and replication policy volumes
have their own ordered rows. Normal collection edits leave history alone; a
commit inserts only the new changeset. Reverse indexes support lookup by DEK
and replication target volume. Named JSON columns retain tags, custom metadata,
key slots, and each changeset's file lists. SQL `NULL` distinguishes a nil
JSON slice or map from an empty array or object.

Blob rows use a single B-tree keyed by the raw SHA-256 reference. Volume lists
store ordered varints; only pending replicas occupy the separate volume-first
lookup table. No replica lookup index is maintained for blobs already on disk.
The benchmark below measures final on-disk bytes per blob and insert throughput
with no pending replicas, 1% pending replicas, or all pending replicas:

```sh
CGO_ENABLED=0 go test ./pkg/stoserver/stodb -run '^$' \
    -bench '^BenchmarkBlobInsert$' -benchtime=100000x
```
