package dbconvert

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"hash/crc32"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/function61/varasto/internal/deprecated/boltdb"
	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stotypes"
	"go.etcd.io/bbolt"
)

const seedDir = "../../../misc/seed-data"

func TestConvertV2Seed(t *testing.T) {
	source := filepath.Join(seedDir, "varasto.db")
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "target.db")
	if err := Convert(context.Background(), source, dest, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(original, after) {
		t.Fatal("original Bolt file changed")
	}
	db, err := stodb.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.View(func(tx *stodb.Tx) error {
		root, err := stodb.Read(tx).Directory("root")
		if err != nil {
			return err
		}
		if root.ReplicationPolicy != "default" || root.Created.IsZero() {
			t.Fatalf("legacy directory upgrades not applied: %+v", root)
		}
		if _, err := stodb.Read(tx).ScheduledJob(stodb.ScheduledJobReconcilereplicationpolicies().ID); err != nil {
			return err
		}
		crcs := checksumsInSeedVolumes(t)
		blobs, err := stodb.Read(tx).BlobsAfter(nil, 10)
		if err != nil {
			return err
		}
		if len(blobs) != 4 {
			t.Fatalf("got %d seed blobs, want 4", len(blobs))
		}
		for _, blob := range blobs {
			if _, found := crcs[string(blob.Crc32)]; !found {
				t.Fatalf("blob %s CRC doesn't match any of the archived blobs", blob.Ref.AsHex())
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestConvertCurrentBoltAndRefuseOverwrite(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	source, err := bbolt.Open(filepath.Join(seedDir, "varasto.db"), 0600, &bbolt.Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	scratch := filepath.Join(t.TempDir(), "v7.db")
	upgraded, err := upgradeIfNeeded(context.Background(), source, scratch, logger)
	if err != nil {
		t.Fatal(err)
	}
	var want stotypes.Blob
	err = upgraded.Update(func(tx *bbolt.Tx) error {
		return boltdb.BlobRepository.Each(func(record any) error {
			b := record.(*stotypes.Blob)
			b.VolumesPendingReplication = []int{384, 2}
			want = *b
			if err := boltdb.BlobRepository.Update(b, tx); err != nil {
				return err
			}
			return boltdb.StopIteration
		}, tx)
	})
	if err := errors.Join(err, upgraded.Close()); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	dest := filepath.Join(dir, "target.db")
	if err := Convert(context.Background(), scratch, dest, logger); err != nil {
		t.Fatal(err)
	}
	if err := Convert(context.Background(), scratch, dest, logger); err == nil {
		t.Fatal("allowed overwriting destination")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	incomplete := filepath.Join(dir, "incomplete.db")
	if err := Convert(cancelled, scratch, incomplete, logger); !errors.Is(err, context.Canceled) {
		t.Fatalf("want cancellation, got %v", err)
	}
	if _, err := os.Stat(incomplete); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial database published: %v", err)
	}
	db, err := stodb.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.View(func(tx *stodb.Tx) error {
		got, err := stodb.Read(tx).Blob(want.Ref)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(&want, got) {
			t.Fatalf("v7 blob changed: want %+v, got %+v", want, got)
		}
		pending, err := stodb.Read(tx).HasPendingReplication(384)
		if err == nil && !pending {
			t.Error("converted pending replica is not indexed")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func checksumsInSeedVolumes(t *testing.T) map[string]struct{} {
	t.Helper()
	f, err := os.Open(filepath.Join(seedDir, "blob-volumes.tar"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	archive := tar.NewReader(f)
	result := map[string]struct{}{}
	var remaining int64 = 8 << 20 // Bound the total logical size, including sparse entries.
	for {
		file, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return result
		}
		if err != nil {
			t.Fatal(err)
		}
		if file.Typeflag == tar.TypeReg {
			if file.Size < 0 || file.Size > remaining {
				t.Fatalf("seed volume archive exceeds the test size limit at %q", file.Name)
			}
			remaining -= file.Size
			checksum := crc32.NewIEEE()
			if _, err := io.CopyN(checksum, archive, file.Size); err != nil {
				t.Fatal(err)
			}
			result[string(checksum.Sum(nil))] = struct{}{}
		}
	}
}
