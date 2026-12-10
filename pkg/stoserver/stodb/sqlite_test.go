package stodb

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/function61/varasto/pkg/stoclient"
	"github.com/function61/varasto/pkg/stotypes"
)

func TestInitialMigrationRollsBackSchemaAndSeed(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "retry.db")
	seedErr := errors.New("seed failed after writing data")
	_, err := open(ctx, path, func(tx *Tx) error {
		if _, err := seedInitialData(tx); err != nil {
			return err
		}
		return seedErr
	})
	if !errors.Is(err, seedErr) {
		t.Fatalf("expected seed failure, got %v", err)
	}

	reader, err := sql.Open("sqlite", sqliteURI(path, true))
	if err != nil {
		t.Fatal(err)
	}
	var version int
	err = reader.QueryRow("SELECT max(version_id) FROM goose_db_version").Scan(&version)
	if err != nil || version != 0 {
		t.Errorf("Goose version = %d, want 0 (err: %v)", version, err)
	}
	var tables int
	err = reader.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name IN ('config', 'nodes')").Scan(&tables)
	if err := errors.Join(err, reader.Close()); err != nil || tables != 0 {
		t.Fatalf("found %d application tables after rollback (err: %v)", tables, err)
	}

	db, err := OpenContext(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var applied bool
	err = db.reader.QueryRow("SELECT is_applied FROM goose_db_version WHERE version_id = 1").Scan(&applied)
	if err != nil || !applied {
		t.Fatalf("migration 1 not applied after retry (err: %v)", err)
	}
	err = db.reader.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name = 'initial_setup'").Scan(&tables)
	if err != nil || tables != 0 {
		t.Fatalf("found %d setup tables after retry (err: %v)", tables, err)
	}
	if err := db.View(func(tx *Tx) error {
		nodeID, err := CfgNodeID.GetRequired(tx)
		if err != nil {
			return err
		}
		if _, err := Read(tx).Node(nodeID); err != nil {
			return err
		}
		_, err = Read(tx).Directory("root")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestLaterSQLMigrationRunsAfterInitialSeed(t *testing.T) {
	ctx := context.Background()
	writer, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	writer.SetMaxOpenConns(1)

	files := fstest.MapFS{
		initialMigrationFile: {Data: []byte("CREATE TABLE seed (value TEXT NOT NULL) STRICT;")},
		"00002_copy_seed.sql": {Data: []byte(`-- +goose Up
CREATE TABLE copied_seed (value TEXT NOT NULL) STRICT;
INSERT INTO copied_seed SELECT value FROM seed;
`)},
	}
	if err := migrate(ctx, writer, files, func(tx *Tx) error {
		_, err := tx.sql.ExecContext(tx.ctx, "INSERT INTO seed VALUES ('seeded')")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	var value string
	err = writer.QueryRow("SELECT value FROM copied_seed").Scan(&value)
	if err != nil || value != "seeded" {
		t.Fatalf("migration 2 did not copy the seeded row: got %q (err: %v)", value, err)
	}
}

func TestOpenForServerWritesInitialClientConfig(t *testing.T) {
	testClientConfigPath(t)
	db, err := OpenForServer(context.Background(), filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	conf, err := stoclient.ReadConfig()
	if err != nil {
		t.Fatal(err)
	}
	var matched bool
	if err := db.View(func(tx *Tx) error {
		return ClientRepository.Each(func(record any) error {
			client := record.(*stotypes.Client)
			if client.Name == "System" && client.AuthToken != "" && client.AuthToken == conf.AuthToken {
				matched = true
			}
			return nil
		}, tx)
	}); err != nil {
		t.Fatal(err)
	}
	if !matched {
		t.Fatal("client config does not match the seeded System client")
	}
}

func TestOpenForServerDoesNotRetryFailedClientConfig(t *testing.T) {
	ctx := context.Background()
	path := testClientConfigPath(t)
	parent := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Dir(parent), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(parent, nil, 0600); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(t.TempDir(), "metadata.db")
	if _, err := OpenForServer(ctx, dbPath); err == nil || !strings.Contains(err.Error(), "database initialized, but could not write client configuration") {
		t.Fatalf("expected a client config error, got %v", err)
	}
	if err := os.Remove(parent); err != nil {
		t.Fatal(err)
	}

	db, err := OpenForServer(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("server should not retry the client config write: %v", err)
	}
}

func testClientConfigPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	path, err := stoclient.ConfigFilePath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenForConversionDoesNotSeed(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "conversion.db")
	db, err := OpenForConversion(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	err = db.reader.QueryRow("SELECT (SELECT count(*) FROM config) + (SELECT count(*) FROM clients)").Scan(&count)
	if err != nil || count != 0 {
		t.Fatalf("conversion schema has %d seeded config or client rows (err: %v)", count, err)
	}
	if _, err := OpenForConversion(ctx, path); err == nil {
		t.Fatal("conversion open accepted an existing file")
	}
}

func TestBlobTransactionsAndPagination(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	const count = blobPageSize*2 + 1
	if err := db.Update(func(tx *Tx) error {
		for i := 0; i < count; i++ {
			b := testBlob(i)
			b.VolumesPendingReplication = []int{300}
			if err := BlobRepository.Insert(&b, tx); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	ref := testBlob(0).Ref
	rollback := errors.New("roll back")
	if err := db.Update(func(tx *Tx) error {
		if err := BlobRepository.Update(&stotypes.Blob{Ref: ref, VolumesPendingReplication: []int{301}}, tx); err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if err := db.View(func(tx *Tx) error {
		c := 0
		err := Read(tx).EachPendingReplication(300, ref, func(b stotypes.BlobRef) error {
			if !bytes.Equal(b, testBlob(c).Ref) {
				t.Fatalf("unexpected replication ref at %d: %x", c, b)
			}
			c++
			return nil
		})
		if c != count {
			t.Errorf("found %d pending refs, want %d", c, count)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Exercise writer callbacks on the same table over multiple pages.
	if err := db.Update(func(tx *Tx) error {
		return BlobRepository.Each(func(record any) error {
			b := record.(*stotypes.Blob)
			b.Referenced = true
			b.VolumesPendingReplication = nil
			return BlobRepository.Update(b, tx)
		}, tx)
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.View(func(tx *Tx) error {
		d := Read(tx)
		n, err := d.PendingReplicationCount()
		if err != nil || n != 0 {
			t.Fatalf("pending index count: %d, %v", n, err)
		}
		seen := 0
		err = BlobRepository.Each(func(record any) error {
			b := record.(*stotypes.Blob)
			if !b.Referenced || !bytes.Equal(b.Ref, testBlob(seen).Ref) {
				t.Errorf("unexpected blob at %d: %+v", seen, b)
			}
			seen++
			return nil
		}, tx)
		if seen != count {
			t.Errorf("found %d blobs, want %d", seen, count)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionAccessPaths(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	collection := stotypes.Collection{
		ID:             "collection",
		Directory:      "root",
		GlobalVersion:  math.MaxUint64,
		EncryptionKeys: []stotypes.KeyEnvelope{{KeyID: "dek"}},
	}
	if err := db.Update(func(tx *Tx) error {
		if err := DirectoryRepository.Update(&stotypes.Directory{ID: "subdirectory", Parent: "root"}, tx); err != nil {
			return err
		}
		return CollectionRepository.Update(&collection, tx)
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.View(func(tx *Tx) error {
		q := Read(tx)
		changes, err := q.CollectionChanges(math.MaxUint64-1, 50)
		if err != nil || len(changes) != 1 || changes[0].Version != math.MaxUint64 {
			t.Errorf("unexpected changefeed page: %v, %v", changes, err)
		}
		collections, err := q.CollectionsByDirectory("root")
		if err != nil || len(collections) != 1 || collections[0].ID != collection.ID {
			t.Errorf("unexpected collections: %v, %v", collections, err)
		}
		dirs, err := q.SubDirectories("root")
		if err != nil || len(dirs) != 1 || dirs[0].ID != "subdirectory" {
			t.Errorf("unexpected directories: %v, %v", dirs, err)
		}
		return q.EachCollectionWithDEK("dek", func(id string) error {
			if id != collection.ID {
				t.Errorf("unexpected collection for DEK: %s", id)
			}
			return ErrStopIteration
		})
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Update(func(tx *Tx) error {
		return CollectionRepository.Delete(&collection, tx)
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.View(func(tx *Tx) error {
		return Read(tx).EachCollectionWithDEK("dek", func(id string) error {
			return fmt.Errorf("stale DEK index entry for %s", id)
		})
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBlobQueryPlans(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	for _, query := range []string{
		"SELECT * FROM blobs WHERE ref = zeroblob(32)",
		"SELECT * FROM blobs WHERE ref > zeroblob(32) ORDER BY ref LIMIT 100",
		"SELECT ref FROM pending_replication WHERE volume_id = 1 AND ref >= zeroblob(32) ORDER BY ref LIMIT 100",
	} {
		var id, parent, unused int
		var detail string
		err := db.reader.QueryRow("EXPLAIN QUERY PLAN "+query).Scan(&id, &parent, &unused, &detail)
		if err != nil || !strings.Contains(detail, "USING PRIMARY KEY") {
			t.Errorf("%s: unexpected plan %q (%v)", query, detail, err)
		}
	}
}

func BenchmarkBlobInsert(b *testing.B) {
	for _, pendingEvery := range []int{0, 100, 1} {
		b.Run(fmt.Sprintf("PendingEvery%d", pendingEvery), func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "benchmark.db")
			db, err := Open(path)
			if err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for start := 0; start < b.N; start += 10_000 {
				tx, err := db.BeginBulk(context.Background())
				if err != nil {
					b.Fatal(err)
				}
				for i := start; i < min(start+10_000, b.N); i++ {
					record := testBlob(i)
					if pendingEvery != 0 && i%pendingEvery == 0 {
						record.VolumesPendingReplication = []int{3}
					}
					if err := BlobRepository.Insert(&record, tx); err != nil {
						_ = tx.Rollback()
						b.Fatal(err)
					}
				}
				if err := tx.Commit(); err != nil {
					b.Fatal(err)
				}
			}
			if err := db.Close(); err != nil {
				b.Fatal(err)
			}
			b.StopTimer()
			info, err := os.Stat(path)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportMetric(float64(info.Size())/float64(b.N), "db-bytes/blob")
		})
	}
}

func openTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "sqlite test #1.db"))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func testBlob(i int) stotypes.Blob {
	ref := make(stotypes.BlobRef, 32)
	binary.BigEndian.PutUint64(ref, uint64(i))
	return stotypes.Blob{
		Ref:             ref,
		EncryptionKeyID: "fzrI6QrlujU",
		Volumes:         []int{2, 1},
		IsCompressed:    true,
		Size:            4 * 1024 * 1024,
		SizeOnDisk:      3 * 1024 * 1024,
		Crc32:           []byte{1, 2, 3, 4},
	}
}
