// Package dbconvert performs offline migration from a Varasto Bolt database.
package dbconvert

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/function61/varasto/internal/deprecated/blorm"
	"github.com/function61/varasto/internal/deprecated/boltdb"
	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
	"go.etcd.io/bbolt"
)

const batchSize = 10_000

func Convert(ctx context.Context, source string, destination string, logger *slog.Logger) error {
	if source == "" || destination == "" {
		return errors.New("source and destination paths are required")
	}
	if err := checkDestination(destination); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The target shares a filesystem with staging so it can be published
	// atomically without replacing a file another process might create.
	dir, err := os.MkdirTemp(filepath.Dir(destination), ".sto-migrate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	bolt, err := bbolt.Open(source, 0600, &bbolt.Options{ReadOnly: true, Timeout: 2 * time.Second})
	if err != nil {
		return fmt.Errorf("open Bolt source (stop the old server first): %w", err)
	}
	defer bolt.Close()

	old, err := upgradeIfNeeded(ctx, bolt, filepath.Join(dir, "legacy.db"), logger)
	if err != nil {
		return err
	}
	if old != bolt {
		defer old.Close()
	}
	staging := filepath.Join(dir, "converted.db")
	if err := copyDatabase(ctx, old, staging, logger); err != nil {
		return err
	}
	// Publishing just the main file is safe only when it contains every
	// committed page. Closing the final SQLite handle checkpoints its WAL.
	if info, err := os.Stat(staging + "-wal"); err == nil && info.Size() != 0 {
		return errors.New("SQLite staging database still has a nonempty WAL")
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := checkDestination(destination); err != nil {
		return err
	}
	if err := os.Link(staging, destination); err != nil {
		return fmt.Errorf("publish SQLite destination %q without overwriting: %w", destination, err)
	}
	logger.Info("Wrote SQLite database", "path", destination)
	return nil
}

func checkDestination(destination string) error {
	for _, path := range []string{destination, destination + "-wal", destination + "-shm", destination + "-journal"} {
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("destination or SQLite sidecar already exists: %q", path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func upgradeIfNeeded(ctx context.Context, bolt *bbolt.DB, scratch string, logger *slog.Logger) (*bbolt.DB, error) {
	var version uint32
	if err := bolt.View(func(tx *bbolt.Tx) error {
		var err error
		version, err = boltdb.ReadSchemaVersion(tx)
		return err
	}); err != nil {
		return nil, fmt.Errorf("read Bolt schema version: %w", err)
	}
	if version == boltdb.CurrentSchemaVersion {
		return bolt, nil
	}
	if version < 2 || version > boltdb.CurrentSchemaVersion {
		return nil, fmt.Errorf("unsupported Bolt schema version %d", version)
	}
	logger.Info("Copying Bolt database to private staging for the legacy upgrade", "schema", version)
	if err := bolt.View(func(tx *bbolt.Tx) error { return tx.CopyFile(scratch, 0600) }); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	work, err := bbolt.Open(scratch, 0600, nil)
	if err != nil {
		return nil, err
	}
	if err := boltdb.Upgrade(work, logger); err != nil {
		_ = work.Close()
		return nil, fmt.Errorf("upgrade scratch Bolt database: %w", err)
	}
	return work, nil
}

func copyDatabase(ctx context.Context, old *bbolt.DB, path string, logger *slog.Logger) error {
	newDB, err := stodb.OpenForConversion(ctx, path)
	if err != nil {
		return err
	}
	if err := transfer(ctx, old, newDB, logger); err != nil {
		return errors.Join(err, newDB.Close())
	}
	return newDB.Close()
}

func transfer(ctx context.Context, old *bbolt.DB, newDB *stodb.DB, logger *slog.Logger) error {
	batch := &writer{db: newDB, ctx: ctx}
	defer func() {
		if batch.tx != nil {
			_ = batch.tx.Rollback()
		}
	}()

	if err := old.View(func(tx *bbolt.Tx) error {
		for _, kind := range []string{
			"Config", "Client", "Node", "KeyEncryptionKey", "ReplicationPolicy", "Volume",
			"VolumeMount", "Directory", "Collection", "IntegrityVerificationJob", "ScheduledJob", "Blob",
		} {
			repo, ok := boltdb.RepoByRecordType[kind]
			if !ok {
				return fmt.Errorf("missing Bolt repository for %s", kind)
			}
			if err := copyRepository(tx, repo, batch, kind, logger); err != nil {
				return fmt.Errorf("convert %s records: %w", kind, err)
			}
		}
		return batch.commit()
	}); err != nil {
		return err
	}

	tx, err := newDB.BeginContext(ctx, false)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	return validate(tx, batch.blobs, batch.pending)
}

func validate(tx *stodb.Tx, blobs int64, pending int64) error {
	actual, err := stodb.Read(tx).BlobCount()
	if err != nil {
		return err
	}
	if actual != blobs {
		return fmt.Errorf("blob count mismatch: expected %s, got %s", formatCount(blobs), formatCount(actual))
	}
	actual, err = stodb.Read(tx).PendingReplicationCount()
	if err != nil {
		return err
	}
	if actual != pending {
		return fmt.Errorf("pending replication count mismatch: expected %s, got %s", formatCount(pending), formatCount(actual))
	}
	if err := tx.CheckDatabase(); err != nil {
		return err
	}
	nodeID, err := stodb.CfgNodeID.GetRequired(tx)
	if err != nil {
		return err
	}
	if _, err := stodb.Read(tx).Node(nodeID); err != nil {
		return fmt.Errorf("validate configured node %q: %w", nodeID, err)
	}
	if _, err := stodb.Read(tx).Directory(stoservertypes.RootFolderId); err != nil {
		return fmt.Errorf("validate root directory: %w", err)
	}
	if _, err := stodb.CfgNodeTLSCertKey.GetRequired(tx); err != nil {
		return err
	}
	return nil
}

func copyRepository(tx *bbolt.Tx, repo blorm.Repository, batch *writer, kind string, logger *slog.Logger) error {
	var count int64
	err := repo.Each(func(record any) error {
		if err := batch.write(record); err != nil {
			return err
		}
		count++
		if count%1_000_000 == 0 {
			logger.Info("Copying records", "type", kind, "copied", formatCount(count))
		}
		return nil
	}, tx)
	if err == nil {
		logger.Info("Finished copying records", "type", kind, "copied", formatCount(count))
	}
	return err
}

type writer struct {
	db      *stodb.DB
	ctx     context.Context
	tx      *stodb.Tx
	rows    int
	blobs   int64
	pending int64
}

func (w *writer) write(record any) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if w.tx == nil {
		tx, err := w.db.BeginBulk(w.ctx)
		if err != nil {
			return err
		}
		w.tx = tx
	}
	if err := w.put(record); err != nil {
		return err
	}
	w.rows++
	if w.rows == batchSize {
		return w.commit()
	}
	return nil
}

func (w *writer) commit() error {
	if w.tx == nil {
		return nil
	}
	err := w.tx.Commit()
	w.tx, w.rows = nil, 0
	return err
}

func (w *writer) put(record any) error {
	switch v := record.(type) {
	case *stotypes.Blob:
		if err := stodb.BlobRepository.Insert(v, w.tx); err != nil {
			return fmt.Errorf("insert blob %x: %w", v.Ref, err)
		}
		w.blobs++
		// The index has one entry for each distinct (volume, ref). The packed
		// list retains the original order, including any legacy duplicates.
		for i, volume := range v.VolumesPendingReplication {
			if !slices.Contains(v.VolumesPendingReplication[:i], volume) {
				w.pending++
			}
		}
		return nil
	case *stotypes.Config:
		return w.tx.PutConfig(v.Key, v.Value)
	case *stotypes.Client:
		return stodb.ClientRepository.Update(v, w.tx)
	case *stotypes.Node:
		return stodb.NodeRepository.Update(v, w.tx)
	case *stotypes.KeyEncryptionKey:
		return stodb.KeyEncryptionKeyRepository.Update(v, w.tx)
	case *stotypes.ReplicationPolicy:
		return stodb.ReplicationPolicyRepository.Update(v, w.tx)
	case *stotypes.Volume:
		return stodb.VolumeRepository.Update(v, w.tx)
	case *stotypes.VolumeMount:
		return stodb.VolumeMountRepository.Update(v, w.tx)
	case *stotypes.Directory:
		return stodb.DirectoryRepository.Update(v, w.tx)
	case *stotypes.Collection:
		return stodb.CollectionRepository.Update(v, w.tx)
	case *stotypes.IntegrityVerificationJob:
		return stodb.IntegrityVerificationJobRepository.Update(v, w.tx)
	case *stotypes.ScheduledJob:
		return stodb.ScheduledJobRepository.Update(v, w.tx)
	default:
		return fmt.Errorf("unsupported record %T", v)
	}
}

func formatCount(count int64) string {
	s := strconv.FormatInt(count, 10)
	var out strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out.WriteByte(' ')
		}
		out.WriteRune(ch)
	}
	return out.String()
}
