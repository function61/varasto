-- SQLite supplies this table-valued PRAGMA at runtime. Declare its shape for
-- sqlc's static analyzer only; this file is not a Goose migration.
CREATE TABLE pragma_quick_check (quick_check TEXT NOT NULL);
CREATE TABLE pragma_application_id (application_id INTEGER NOT NULL);
