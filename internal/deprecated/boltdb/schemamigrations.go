package boltdb

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/function61/varasto/internal/deprecated/blorm"
	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stoserver/stokeystore"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
	"github.com/function61/varasto/pkg/stoutils"
	"go.etcd.io/bbolt"
)

/*	Schema versions

	v0
	==
	  Changes: no versioning in use
	Migration: n/a

	v1
	==
	  Changes: started schema versioning, added SMART backend type detection to bootstrap
	Migration: change backup header to signature vN, add your desired SMART backend to Node JSON

	v2
	==
	  Changes: added index to DEK to bring back deduplication
	Migration: change backup header to signature vN, import

	v3 (and onwards)
	==
	  Changes: described in function comment
	Migration: automatic
*/

func Upgrade(db *bbolt.DB, logger *slog.Logger) error {
	return db.Update(func(tx *bbolt.Tx) error {
		return upgradeTransaction(tx, logger)
	})
}

// returns blorm.ErrBucketNotFound if bootstrap required
func upgradeTransaction(tx *bbolt.Tx, logger *slog.Logger) error {
	// the migrations will continue until morale improves
	for {
		schemaVersionInDB, err := ReadSchemaVersion(tx)
		if err != nil {
			return err
		}

		// no migration needed (or migrations reached a happy level)
		if schemaVersionInDB == CurrentSchemaVersion {
			return nil
		}

		schemaVersionAfterMigration := schemaVersionInDB + 1

		logger.Info("Migrating Bolt schema", "from", schemaVersionInDB, "to", schemaVersionAfterMigration)

		if err := migrate(schemaVersionInDB, tx); err != nil {
			return err
		}

		if err := WriteSchemaVersion(schemaVersionAfterMigration, tx); err != nil {
			return err
		}
	}
}

func migrate(schemaVersionInDB uint32, tx *bbolt.Tx) error {
	migrator, found := map[uint32]func(tx *bbolt.Tx) error{
		2: from2to3,
		3: from3to4,
		4: from4to5,
		5: from5to6,
		6: from6to7,
		7: from7to8,
	}[schemaVersionInDB]
	if !found {
		return fmt.Errorf(
			"schema migration %d -> %d not supported",
			schemaVersionInDB,
			schemaVersionInDB+1)
	}

	return migrator(tx)
}

// sets these attributes:
// - directory.ReplicationPolicy
// - coll.ReplicationPolicy
// - volume.Zone
// - replicationPolicy.Zones = 1
func from2to3(tx *bbolt.Tx) error {
	if err := CollectionRepository.Each(func(record any) error {
		coll := record.(*stotypes.Collection)
		coll.ReplicationPolicy = "default"
		return CollectionRepository.Update(coll, tx)
	}, tx); err != nil {
		return err
	}

	dir, err := Read(tx).Directory(stoservertypes.RootFolderId)
	if err != nil {
		return err
	}
	dir.ReplicationPolicy = "default"
	if err := DirectoryRepository.Update(dir, tx); err != nil {
		return err
	}

	if err := VolumeRepository.Each(func(record any) error {
		vol := record.(*stotypes.Volume)
		vol.Zone = "Default"
		return VolumeRepository.Update(vol, tx)
	}, tx); err != nil {
		return err
	}

	if err := ReplicationPolicyRepository.Each(func(record any) error {
		vol := record.(*stotypes.ReplicationPolicy)
		vol.MinZones = 1
		return ReplicationPolicyRepository.Update(vol, tx)
	}, tx); err != nil {
		return err
	}

	return nil
}

// add scheduled task: "update check"
func from3to4(tx *bbolt.Tx) error {
	return ScheduledJobRepository.Update(stodb.ScheduledJobSeedVersionUpdateCheck(), tx)
}

// - fill GlobalVersion index for changefeed
// - rename IMDB and TMDb metadata keys
func from4to5(tx *bbolt.Tx) error {
	nextGlobalVersion := uint64(1)

	keyStore, err := loadAndFillKeyStore(tx)
	if err != nil {
		return err
	}

	if err := CollectionRepository.Each(func(record any) error {
		coll := record.(*stotypes.Collection)

		move := func(from string, to string) {
			if value, has := coll.Metadata[from]; has {
				coll.Metadata[to] = value
				delete(coll.Metadata, from)
			}
		}

		move("imdb.id", stoservertypes.MetadataImdbId)
		move("themoviedb.id", stoservertypes.MetadataTheMovieDbMovieId)
		move("themoviedb.episode_id", stoservertypes.MetadataTheMovieDbTvEpisodeId)
		move("themoviedb.tv_id", stoservertypes.MetadataTheMovieDbTvId)

		// deletes are no-op if key does not exist
		delete(coll.Metadata, "thumbnail_url")
		delete(coll.Metadata, "backdrop_url")

		if coll.GlobalVersion == 0 {
			// make sure each collection gets unique version
			nextGlobalVersion++

			coll.GlobalVersion = nextGlobalVersion
		}

		return CollectionRepository.Update(coll, tx)
	}, tx); err != nil {
		return err
	}

	return DirectoryRepository.Each(func(record any) error {
		dir := record.(*stotypes.Directory)

		move := func(from string, to string) {
			if value, has := dir.Deprecated1[from]; has {
				dir.Deprecated1[to] = value
				delete(dir.Deprecated1, from)
			}
		}

		delete(dir.Deprecated1, "thumbnail_url")
		delete(dir.Deprecated1, "backdrop_url")

		move("imdb.id", stoservertypes.MetadataImdbId)
		move("themoviedb.id", stoservertypes.MetadataTheMovieDbMovieId)
		move("themoviedb.episode_id", stoservertypes.MetadataTheMovieDbTvEpisodeId)
		move("themoviedb.tv_id", stoservertypes.MetadataTheMovieDbTvId)

		if len(dir.Deprecated1) > 0 {
			metaColl, err := metaCollForDir(dir, tx, keyStore)
			if err != nil {
				return err
			}

			metaColl.Metadata = dir.Deprecated1
			dir.Deprecated1 = nil

			if err := CollectionRepository.Update(metaColl, tx); err != nil {
				return err
			}
		}

		if dir.Deprecated2 != "" {
			metaColl, err := metaCollForDir(dir, tx, keyStore)
			if err != nil {
				return err
			}

			metaColl.Description = dir.Deprecated2

			if err := CollectionRepository.Update(metaColl, tx); err != nil {
				return err
			}
		}

		return DirectoryRepository.Update(dir, tx)
	}, tx)
}

func from5to6(tx *bbolt.Tx) error {
	oldestKnownTimestamp := time.Now()

	// A key-encryption key must exist before content can be stored.
	if err := KeyEncryptionKeyRepository.Each(func(record any) error {
		kek := record.(*stotypes.KeyEncryptionKey)

		if kek.Created.Before(oldestKnownTimestamp) {
			oldestKnownTimestamp = kek.Created
		}

		return nil
	}, tx); err != nil {
		return err
	}

	return DirectoryRepository.Each(func(record any) error {
		dir := record.(*stotypes.Directory)
		dir.Created = oldestKnownTimestamp
		return DirectoryRepository.Update(dir, tx)
	}, tx)
}

// Converts legacy integrity reports to structured issues.
func from6to7(tx *bbolt.Tx) error {
	return IntegrityVerificationJobRepository.Each(func(record any) error {
		job := record.(*stotypes.IntegrityVerificationJob)
		if job.Deprecated1 == "" {
			return nil
		}
		job.Issues = stotypes.IntegrityIssuesFromLegacyReport(job.Deprecated1)
		job.Deprecated1 = ""

		return IntegrityVerificationJobRepository.Update(job, tx)
	}, tx)
}

// Adds the scheduled job for discovering replication-policy problems.
func from7to8(tx *bbolt.Tx) error {
	return ScheduledJobRepository.Update(stodb.ScheduledJobReconcilereplicationpolicies(), tx)
}

// These routines implement the historical v4 directory-metadata upgrade
// without importing the live server and its SQLite-backed handlers.
func loadAndFillKeyStore(tx *bbolt.Tx) (*stokeystore.Store, error) {
	keys := stokeystore.New()
	err := KeyEncryptionKeyRepository.Each(func(record any) error {
		return keys.RegisterPrivateKey(record.(*stotypes.KeyEncryptionKey).PrivateKey)
	}, tx)
	return keys, err
}

func metaCollForDir(dir *stotypes.Directory, tx *bbolt.Tx, keys *stokeystore.Store) (*stotypes.Collection, error) {
	if dir.MetaCollection != "" {
		return Read(tx).Collection(dir.MetaCollection)
	}

	// Find the effective replication policy, as when creating a collection.
	parent := dir
	visited := map[string]bool{}
	for parent.ReplicationPolicy == "" {
		if visited[parent.ID] {
			return nil, fmt.Errorf("cycle in legacy directory hierarchy at %q", parent.ID)
		}
		visited[parent.ID] = true
		var err error
		parent, err = Read(tx).Directory(parent.Parent)
		if err != nil {
			return nil, err
		}
	}
	policy, err := Read(tx).ReplicationPolicy(parent.ReplicationPolicy)
	if err != nil {
		return nil, err
	}
	if len(policy.DesiredVolumes) == 0 {
		return nil, fmt.Errorf("replication policy %q has no volumes", policy.ID)
	}

	fingerprints := []string{}
	if err := KeyEncryptionKeyRepository.Each(func(record any) error {
		fingerprints = append(fingerprints, record.(*stotypes.KeyEncryptionKey).Fingerprint)
		return nil
	}, tx); err != nil {
		return nil, err
	}
	var dek [32]byte
	if _, err := rand.Read(dek[:]); err != nil {
		return nil, err
	}
	envelope, err := keys.EncryptDEK(stoutils.EncryptionKeyID.New(), dek[:], fingerprints)
	if err != nil {
		return nil, err
	}
	collection := &stotypes.Collection{
		ID:                stoutils.CollectionID.New(),
		Created:           time.Now(),
		Directory:         dir.ID,
		Name:              stoservertypes.StoDirMetaName,
		ReplicationPolicy: policy.ID,
		EncryptionKeys:    []stotypes.KeyEnvelope{*envelope},
		Changesets:        []stotypes.CollectionChangeset{},
		Metadata:          map[string]string{},
		Tags:              []string{},
	}
	if _, err := Read(tx).Collection(collection.ID); err == nil {
		return nil, fmt.Errorf("generated already existing collection ID %q", collection.ID)
	} else if !errors.Is(err, blorm.ErrNotFound) {
		return nil, err
	}
	collection.BumpGlobalVersion()
	dir.MetaCollection = collection.ID
	return collection, DirectoryRepository.Update(dir, tx)
}
