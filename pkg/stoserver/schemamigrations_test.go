package stoserver

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/function61/gokit/testing/assert"
	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stotypes"
	"go.etcd.io/bbolt"
)

func TestFrom6To7IntegrityVerificationIssues(t *testing.T) {
	db, err := bbolt.Open(filepath.Join(t.TempDir(), "db"), 0600, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const blobRef = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	legacyReport := "blob " + blobRef + ": read failed\n" +
		"blob " + blobRef + " size mismatch; expected=10 got=9\n" +
		"Completed with 2 error(s)\n" +
		"maximum errors detected; aborting job\n"

	if err := db.Update(func(tx *bbolt.Tx) error {
		if err := stodb.IntegrityVerificationJobRepository.Bootstrap(tx); err != nil {
			return err
		}

		return stodb.IntegrityVerificationJobRepository.Update(&stotypes.IntegrityVerificationJob{
			ID:          "job",
			Deprecated1: legacyReport,
		}, tx)
	}); err != nil {
		t.Fatal(err)
	}

	if err := db.Update(from6to7); err != nil {
		t.Fatal(err)
	}

	if err := db.View(func(tx *bbolt.Tx) error {
		job := &stotypes.IntegrityVerificationJob{}
		if err := stodb.IntegrityVerificationJobRepository.OpenByPrimaryKey([]byte("job"), job, tx); err != nil {
			return err
		}

		assert.Assert(t, len(job.Issues) == 3)
		assert.Equal(t, job.Issues[0].Blob.AsHex(), blobRef)
		assert.Equal(t, job.Issues[0].Problem, "read failed")
		assert.Equal(t, job.Issues[1].Blob.AsHex(), blobRef)
		assert.Equal(t, job.Issues[1].Problem, "size mismatch; expected=10 got=9")
		assert.Assert(t, job.Issues[2].Blob == nil)
		assert.Equal(t, job.Issues[2].Problem, "maximum errors detected; aborting job")
		assert.Equal(t, job.Deprecated1, "")

		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeFrom7AddsReconciliationJob(t *testing.T) {
	db, err := bbolt.Open(filepath.Join(t.TempDir(), "db"), 0600, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const blobHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	ref, err := stotypes.BlobRefFromHex(blobHex)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Update(func(tx *bbolt.Tx) error {
		if err := stodb.WriteSchemaVersion(7, tx); err != nil {
			return err
		}
		if err := stodb.ScheduledJobRepository.Bootstrap(tx); err != nil {
			return err
		}
		if err := stodb.IntegrityVerificationJobRepository.Bootstrap(tx); err != nil {
			return err
		}
		return stodb.IntegrityVerificationJobRepository.Update(&stotypes.IntegrityVerificationJob{
			ID:     "verification",
			Issues: []stotypes.IntegrityVerificationIssue{{Blob: ref, Problem: "read failed"}},
		}, tx)
	}); err != nil {
		t.Fatal(err)
	}

	if err := validateSchemaVersionAndMigrateIfNeeded(db, slog.Default()); err != nil {
		t.Fatal(err)
	}

	if err := db.View(func(tx *bbolt.Tx) error {
		version, err := stodb.ReadSchemaVersion(tx)
		if err != nil {
			return err
		}
		assert.Equal(t, version, uint32(8))

		want := stodb.ScheduledJobReconcilereplicationpolicies()
		var scheduled stotypes.ScheduledJob
		if err := stodb.ScheduledJobRepository.OpenByPrimaryKey([]byte(want.ID), &scheduled, tx); err != nil {
			return err
		}
		assert.Equal(t, scheduled.Kind, want.Kind)
		assert.Equal(t, scheduled.Schedule, want.Schedule)
		assert.Equal(t, scheduled.Enabled, want.Enabled)

		var verification stotypes.IntegrityVerificationJob
		if err := stodb.IntegrityVerificationJobRepository.OpenByPrimaryKey([]byte("verification"), &verification, tx); err != nil {
			return err
		}
		assert.Equal(t, len(verification.Issues), 1)
		assert.Equal(t, verification.Issues[0].Blob.AsHex(), blobHex)
		assert.Equal(t, verification.Issues[0].Problem, "read failed")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
