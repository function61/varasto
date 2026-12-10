# Metadata database transition: Bolt to SQLite

| | Before | After |
|---|---|---|
| Database | Embedded BoltDB (`bbolt`) | Embedded SQLite (`modernc.org/sqlite`, no CGO) |
| Data access | blorm, a handwritten ORM | SQL with sqlc-generated Go queries |
| Schema changes | Custom Go upgrades | Forward-only Goose migrations, starting with one initial migration |

The SQLite `blobs` table stores raw 32-byte hashes as primary keys without a
separate rowid. Volume lists use packed integers, and only pending replicas
occupy the replication lookup table. Blob payloads remain on the existing volumes.
Only the separate `sto-migrate-old-db` executable depends on Bolt and blorm.

## Production restore rehearsal

On 10 December 2026, a **2.83 GB** production backup was restored to a temporary
Bolt database and converted to SQLite. The size comparison is against the
original production database, not the temporary Bolt restore or the backup file.

| Measurement | Result |
|---|---:|
| Original Bolt database | 6.85 GB |
| Converted SQLite database | 1.56 GB (1 557 893 120 bytes) |
| Reduction in database file size | About 5.29 GB (77%) |
| Restore backup to temporary Bolt database | 2m 8s |
| Convert to SQLite and validate | 5m 44s |
| Total restore and conversion time | 7m 52s |

The converter's built-in checks passed. No server was started during this
rehearsal. For a normal cutover from a Bolt database file, skip the backup
restore step.

## Test a restored database without writing to blob stores

Point `db_location` at the restored **copy**, never at the live production
database, and start the test server with:

```sh
sto server --blob-mode=read-only
```

The test instance can download blobs and run integrity checks, but cannot
write to blob stores, delete blobs from storage, or initialize volumes.
Uploads that don't require new blobs can still succeed. Its restored SQLite
database remains writable, including blob deletion bookkeeping.
Replication stays off, and the media scanner and FUSE projector don't start
automatically. You can start them manually; first check that their client
configuration doesn't point at production. Run the test instance separately
from production, and use read-only mounts or storage credentials where
possible as an extra safeguard.

## Offline cutover

1. Stop the old Varasto server. Keep an offline backup of its database and client configuration.
2. Run the separate converter:

   ```sh
   sto-migrate-old-db -source /path/to/varasto.db -destination /path/to/varasto.sqlite
   ```

   The source is not modified. For Bolt schema v2–v7 the converter upgrades a
   private staging copy before conversion; v8 is read directly. Leave room next
   to the destination for the new database and SQLite journal files, plus a
   temporary copy of the old database if its schema is older than v8. Use a
   local filesystem supporting SQLite locking and hard links.
3. Set `db_location` in the server configuration to the converted SQLite file
   and start the new server with `sto server --blob-mode=read-write`. For deployments
   that use a fixed path, move the original aside before installing the SQLite
   file at that path. Ensure the server account can write the database and its directory.
   Blob volumes and client configuration do not change.
4. Verify that collections and volumes are visible and that a stored file can
   be read. Keep the original Bolt database until satisfied. Returning to the
   original after accepting writes on SQLite would lose those metadata updates.

Metadata import, export, and built-in backups are temporarily unavailable in
this release. Before accepting production writes, arrange and test an offline
backup of the new SQLite database. With Varasto stopped, copy the database
together with any remaining `-wal` sidecar and store the copy securely.
