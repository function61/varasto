package stodb

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
)

func TestMetadataRoundTrips(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	at := time.Date(2026, 12, 10, 11, 12, 13, 123456789, time.UTC)

	t.Run("node", func(t *testing.T) {
		checkMetadataRoundTrip(t, db, NodeRepository, &stotypes.Node{
			ID:           "node",
			Addr:         "https://example.test",
			Name:         "Test node",
			TLSCert:      "test certificate\n",
			SmartBackend: stoservertypes.SmartBackendSmartCtlViaDocker,
		})
	})
	t.Run("client", func(t *testing.T) {
		checkMetadataRoundTrip(t, db, ClientRepository, &stotypes.Client{
			ID:        "client",
			Created:   at,
			AuthToken: "test token",
			Name:      "Test client",
		})
	})
	t.Run("key encryption key", func(t *testing.T) {
		checkMetadataRoundTrip(t, db, KeyEncryptionKeyRepository, &stotypes.KeyEncryptionKey{
			ID:          "key",
			Kind:        "ecdsa",
			Bits:        256,
			Created:     at,
			Label:       "Test key",
			Fingerprint: "test fingerprint",
			PublicKey:   "test public key\n",
			PrivateKey:  "test private key\n",
		})
	})
	t.Run("replication policy", func(t *testing.T) {
		policy := &stotypes.ReplicationPolicy{
			ID:             "policy",
			Name:           "Test policy",
			DesiredVolumes: []int{9, 3, 5, 9},
			MinZones:       2,
		}
		checkMetadataRoundTrip(t, db, ReplicationPolicyRepository, policy)
		checkVolumePolicy(t, db, 9, &policy.Name)
		policy.DesiredVolumes = []int{}
		checkMetadataRoundTrip(t, db, ReplicationPolicyRepository, policy)
		checkVolumePolicy(t, db, 9, nil)
		policy.DesiredVolumes = nil
		checkMetadataRoundTrip(t, db, ReplicationPolicyRepository, policy)
	})
	t.Run("volume", func(t *testing.T) {
		volume := &stotypes.Volume{
			ID:                 9,
			UUID:               "test uuid",
			Label:              "Test volume",
			Description:        "Test description",
			Notes:              "Test notes",
			SerialNumber:       "test serial",
			Technology:         "disk",
			SmartID:            "test SMART ID",
			SmartReport:        `{"passed":true}`,
			Zone:               "Test zone",
			Enclosure:          "Test enclosure",
			EnclosureSlot:      2,
			Manufactured:       time.Date(1965, 6, 4, 0, 0, 0, 0, time.UTC),
			WarrantyEnds:       at,
			Quota:              1 << 40,
			BlobSizeTotal:      1 << 37,
			BlobCount:          777,
			Decommissioned:     &at,
			DecommissionReason: "Retired",
		}
		checkMetadataRoundTrip(t, db, VolumeRepository, volume)
		volume.Decommissioned = nil
		volume.SmartReport = ""
		checkMetadataRoundTrip(t, db, VolumeRepository, volume)
		if err := db.View(func(tx *Tx) error {
			row, err := tx.q.GetVolume(tx.ctx, int64(volume.ID))
			if err == nil && row.SmartReportJSON.Valid {
				t.Error("an absent SMART report must be stored as SQL NULL")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("volume mount", func(t *testing.T) {
		checkMetadataRoundTrip(t, db, VolumeMountRepository, &stotypes.VolumeMount{
			ID:         "mount",
			Volume:     9,
			Node:       "node",
			Driver:     "test driver",
			DriverOpts: "/test/path",
		})
	})
	t.Run("integrity verification job", func(t *testing.T) {
		sample := ""
		job := &stotypes.IntegrityVerificationJob{
			ID:                   "verification",
			Started:              at,
			Completed:            at.Add(time.Hour),
			SampleSpecification:  &sample,
			VolumeID:             9,
			LastCompletedBlobRef: bytes.Repeat([]byte{0xab}, 32),
			BytesScanned:         math.MaxUint64,
			BytesSkipped:         1 << 63,
			Issues:               []stotypes.IntegrityVerificationIssue{{Problem: "Test issue"}},
		}
		checkMetadataRoundTrip(t, db, IntegrityVerificationJobRepository, job)
		job.Completed = time.Time{}
		job.SampleSpecification = nil
		job.LastCompletedBlobRef = nil
		checkMetadataRoundTrip(t, db, IntegrityVerificationJobRepository, job)
	})
	t.Run("scheduled job", func(t *testing.T) {
		job := &stotypes.ScheduledJob{
			ID:          "scheduled",
			Kind:        "test",
			Description: "Test schedule",
			Schedule:    "0 1 * * *",
			Enabled:     true,
			NextRun:     at.Add(time.Hour),
			LastRun: &stotypes.ScheduledJobLastRun{
				Started:  at,
				Finished: at.Add(time.Minute),
				Error:    "Test failure",
			},
		}
		checkMetadataRoundTrip(t, db, ScheduledJobRepository, job)
		job.Enabled = false
		job.LastRun = nil
		checkMetadataRoundTrip(t, db, ScheduledJobRepository, job)
	})
	t.Run("directory", func(t *testing.T) {
		checkMetadataRoundTrip(t, db, DirectoryRepository, &stotypes.Directory{
			ID:                "dir",
			Created:           at,
			MetaCollection:    "metadata",
			Parent:            "root",
			Name:              "Test directory",
			Type:              "generic",
			Sensitivity:       2,
			ReplicationPolicy: "policy",
			Deprecated1:       map[string]string{"old": "value"},
			Deprecated2:       "Legacy description",
		})
	})
	t.Run("collection", func(t *testing.T) {
		collection := &stotypes.Collection{
			ID:                "collection",
			Created:           at,
			Directory:         "dir",
			Name:              "Test collection",
			Description:       "Test description",
			Sensitivity:       2,
			ReplicationPolicy: "policy",
			Head:              "change",
			EncryptionKeys: []stotypes.KeyEnvelope{{
				KeyID: "dek",
				Slots: []stotypes.KeySlot{{KekFingerprint: "kek", KeyEncrypted: []byte{1, 2, 3}}},
			}},
			Changesets: []stotypes.CollectionChangeset{{
				ID:           "change",
				Created:      at,
				FilesCreated: []stotypes.File{{Path: "test.txt", Created: at, Modified: at, Size: 42, BlobRefs: []string{"ref"}}},
			}},
			Metadata:      map[string]string{"artist": "Test artist"},
			Rating:        4,
			Tags:          []string{"apple", "pear"},
			GlobalVersion: math.MaxUint64,
		}
		checkMetadataRoundTrip(t, db, CollectionRepository, collection)
		collection.Changesets = nil
		collection.Metadata = map[string]string{}
		collection.Tags = []string{}
		checkMetadataRoundTrip(t, db, CollectionRepository, collection)
	})
}

func checkMetadataRoundTrip[T any, K ~string | ~int64, Row any](
	t *testing.T,
	db *DB,
	repo metadataRepository[T, K, Row],
	want *T,
) {
	t.Helper()
	if err := db.Update(func(tx *Tx) error {
		return repo.Update(want, tx)
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.View(func(tx *Tx) error {
		got, err := repo.load(tx, repo.id(want))
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("load mismatch:\ngot:  %+v\nwant: %+v", *got, *want)
		}
		found := false
		err = repo.Each(func(record any) error {
			value := record.(*T)
			if repo.id(value) != repo.id(want) {
				return nil
			}
			found = true
			if !reflect.DeepEqual(value, want) {
				t.Errorf("iteration mismatch:\ngot:  %+v\nwant: %+v", *value, *want)
			}
			return ErrStopIteration
		}, tx)
		if err == nil && !found {
			t.Error("record missing from iteration")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMetadataColumnConstraints(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	for _, invalid := range []string{
		`UPDATE replication_policies SET desired_volumes_present = 2`,
		`UPDATE directories SET legacy_metadata_json = '[]'`,
		`UPDATE directories SET legacy_metadata_json = '['`,
		`UPDATE volumes SET smart_report_json = '[]'`,
		`UPDATE volumes SET smart_report_json = '{'`,
		`UPDATE scheduled_jobs SET enabled = 2`,
		`UPDATE scheduled_jobs SET last_run_started = '2026-12-10T00:00:00Z'`,
	} {
		if _, err := db.writer.Exec(invalid); err == nil {
			t.Errorf("accepted invalid metadata: %s", invalid)
		}
	}

	// Clearing a JSON object is allowed; SQL NULL is distinct from an empty object.
	if _, err := db.writer.Exec(`UPDATE directories SET legacy_metadata_json = NULL`); err != nil {
		t.Fatal(err)
	}
	if err := db.View(func(tx *Tx) error {
		directory, err := Read(tx).Directory("root")
		if err != nil {
			return err
		}
		if directory.Deprecated1 != nil {
			return errors.New("expected SQL NULL to decode as a nil metadata map")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func checkVolumePolicy(t *testing.T, db *DB, volumeID int, want *string) {
	t.Helper()
	if err := db.View(func(tx *Tx) error {
		got, err := Read(tx).ReplicationPolicyNameForVolume(volumeID)
		if err == nil && !reflect.DeepEqual(got, want) {
			t.Errorf("unexpected policy lookup for volume %d", volumeID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
