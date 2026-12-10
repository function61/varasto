package stoserver

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/function61/varasto/internal/deprecated/dbconvert"
	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stotypes"
)

func TestConvertedSeedCanReadAllBlobs(t *testing.T) {
	const seedDir = "../../misc/seed-data"
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	work := t.TempDir()
	path := filepath.Join(work, "metadata.db")
	if err := dbconvert.Convert(ctx, filepath.Join(seedDir, "varasto.db"), path, logger); err != nil {
		t.Fatal(err)
	}
	extractVolumes(t, filepath.Join(seedDir, "blob-volumes.tar"), work)
	db, err := stodb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Update(func(tx *stodb.Tx) error {
		return stodb.VolumeMountRepository.Each(func(record any) error {
			mount := record.(*stotypes.VolumeMount)
			mount.DriverOpts = filepath.Join(work, filepath.Base(filepath.ToSlash(mount.DriverOpts)))
			return stodb.VolumeMountRepository.Update(mount, tx)
		}, tx)
	}); err != nil {
		t.Fatal(err)
	}
	conf, err := readConfigFromDatabase(ctx, db, &ServerConfigFile{DBLocation: path}, logger, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.FailedMountNames) != 0 || !conf.DiskAccess.IsMounted(1) || !conf.DiskAccess.IsMounted(2) {
		t.Fatalf("seed volumes not mounted: %v", conf.FailedMountNames)
	}

	var blobs []stotypes.Blob
	keys := map[string][]stotypes.KeyEnvelope{}
	if err := db.View(func(tx *stodb.Tx) error {
		if err := stodb.CollectionRepository.Each(func(record any) error {
			coll := record.(*stotypes.Collection)
			for _, key := range coll.EncryptionKeys {
				keys[key.KeyID] = coll.EncryptionKeys
			}
			return nil
		}, tx); err != nil {
			return err
		}
		return stodb.BlobRepository.Each(stodb.Appender(&blobs), tx)
	}); err != nil {
		t.Fatal(err)
	}
	if len(blobs) != 4 {
		t.Fatalf("got %d seed blobs, want 4", len(blobs))
	}
	for _, blob := range blobs {
		volumeID, err := conf.DiskAccess.BestVolumeID(blob.Volumes)
		if err != nil {
			t.Fatal(err)
		}
		body, err := conf.DiskAccess.Fetch(ctx, blob.Ref, keys[blob.EncryptionKeyID], volumeID)
		if err != nil {
			t.Fatalf("fetch %s: %v", blob.Ref.AsHex(), err)
		}
		// Reading to EOF checks the decrypted contents against the stored SHA-256.
		n, readErr := io.Copy(io.Discard, body)
		if err := errors.Join(readErr, body.Close()); err != nil {
			t.Fatalf("verify %s: %v", blob.Ref.AsHex(), err)
		}
		if n != int64(blob.Size) {
			t.Fatalf("blob %s size mismatch: %d != %d", blob.Ref.AsHex(), n, blob.Size)
		}
	}
}

func TestDatabaseExportUnavailable(t *testing.T) {
	for _, suffix := range []string{"", "?raw=true"} {
		req := httptest.NewRequest(http.MethodGet, "/api_v2/database/export"+suffix, nil)
		resp := httptest.NewRecorder()
		(&handlers{}).DatabaseExport(nil, resp, req)
		if resp.Code != http.StatusNotImplemented || resp.Body.String() != "temporarily not implemented\n" {
			t.Fatalf("unexpected export response: %d %q", resp.Code, resp.Body.String())
		}
	}
}

func extractVolumes(t *testing.T, archivePath string, dest string) {
	t.Helper()
	f, err := os.Open(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	reader := tar.NewReader(f)
	var remaining int64 = 8 << 20 // Bound the total logical size, including sparse entries.
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Clean(header.Name)
		if !filepath.IsLocal(name) {
			t.Fatalf("invalid seed volume path: %q", header.Name)
		}
		target := filepath.Join(dest, name)
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0700); err != nil {
				t.Fatal(err)
			}
		case tar.TypeReg:
			if header.Size < 0 || header.Size > remaining {
				t.Fatalf("seed volume archive exceeds the test size limit at %q", header.Name)
			}
			remaining -= header.Size
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				t.Fatal(err)
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, copyErr := io.CopyN(out, reader, header.Size)
			if err := errors.Join(copyErr, out.Close()); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("unexpected tar entry type %v", header.Typeflag)
		}
	}
}
