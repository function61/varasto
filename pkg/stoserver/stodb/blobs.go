package stodb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/function61/varasto/pkg/stoserver/stodb/internal/dbsql"
	"github.com/function61/varasto/pkg/stotypes"
)

const (
	blobPageSize = 512
	referenced   = 1 << 0
	compressed   = 1 << 1
)

var BlobRepository blobRepository

type blobRepository struct{}

func (d *Lookups) Blob(ref stotypes.BlobRef) (*stotypes.Blob, error) {
	row, err := d.tx.q.GetBlob(d.tx.ctx, ref)
	if err != nil {
		return nil, err
	}
	return decodeBlob(row)
}

func (d *Lookups) BlobsAfter(ref stotypes.BlobRef, limit int) ([]stotypes.Blob, error) {
	rows, err := d.tx.q.ListBlobsAfter(d.tx.ctx, dbsql.ListBlobsAfterParams{
		Cursor:   blobCursor(ref),
		PageSize: int64(limit),
	})
	if err != nil {
		return nil, err
	}
	return decodeBlobs(rows)
}

func (d *Lookups) BlobsFrom(ref stotypes.BlobRef, limit int) ([]stotypes.Blob, error) {
	rows, err := d.tx.q.ListBlobsFrom(d.tx.ctx, dbsql.ListBlobsFromParams{
		Cursor:   blobCursor(ref),
		PageSize: int64(limit),
	})
	if err != nil {
		return nil, err
	}
	return decodeBlobs(rows)
}

func decodeBlobs(rows []dbsql.Blob) ([]stotypes.Blob, error) {
	blobs := make([]stotypes.Blob, 0, len(rows))
	for _, row := range rows {
		blob, err := decodeBlob(row)
		if err != nil {
			return nil, err
		}
		blobs = append(blobs, *blob)
	}
	return blobs, nil
}

func (blobRepository) Each(fn func(record any) error, tx *Tx) error {
	if tx.writable {
		if err := tx.prepare(); err != nil {
			return err
		}
	}
	var after stotypes.BlobRef
	for {
		page, err := Read(tx).BlobsAfter(after, blobPageSize)
		if err != nil {
			return err
		}
		for i := range page {
			after = page[i].Ref
			if err := fn(&page[i]); err != nil {
				return iterationError(err)
			}
		}
		if len(page) < blobPageSize {
			return nil
		}
	}
}

// Skip the previous-row lookup when the caller already knows the blob is new.
func (blobRepository) Insert(blob *stotypes.Blob, tx *Tx) error {
	params := encodeBlob(blob)
	if err := tx.q.InsertBlob(tx.ctx, params); err != nil {
		return err
	}
	return syncPendingReplication(tx, blob.Ref, nil, blob.VolumesPendingReplication)
}

func (r blobRepository) Update(blob *stotypes.Blob, tx *Tx) error {
	old, err := tx.q.GetBlob(tx.ctx, blob.Ref)
	if errors.Is(err, ErrNotFound) {
		return r.Insert(blob, tx)
	}
	if err != nil {
		return err
	}
	current := encodeBlob(blob)
	if err := tx.q.UpdateBlob(tx.ctx, dbsql.UpdateBlobParams{
		Ref:            current.Ref,
		DekID:          current.DekID,
		Volumes:        current.Volumes,
		PendingVolumes: current.PendingVolumes,
		Flags:          current.Flags,
		Size:           current.Size,
		SizeOnDisk:     current.SizeOnDisk,
		CRC:            current.CRC,
	}); err != nil {
		return err
	}
	if slices.Equal(old.PendingVolumes, current.PendingVolumes) {
		return nil
	}
	before, err := unpackVolumes(old.PendingVolumes)
	if err != nil {
		return err
	}
	return syncPendingReplication(tx, blob.Ref, before, blob.VolumesPendingReplication)
}

func (blobRepository) Delete(blob *stotypes.Blob, tx *Tx) error {
	old, err := tx.q.GetBlob(tx.ctx, blob.Ref)
	if err != nil {
		return err
	}
	pending, err := unpackVolumes(old.PendingVolumes)
	if err != nil {
		return err
	}
	if err := syncPendingReplication(tx, blob.Ref, pending, nil); err != nil {
		return err
	}
	return tx.q.DeleteBlob(tx.ctx, blob.Ref)
}

func (d *Lookups) EachPendingReplication(volumeID int, from stotypes.BlobRef, fn func(ref stotypes.BlobRef) error) error {
	page, err := d.tx.q.ListPendingReplicationFrom(d.tx.ctx, dbsql.ListPendingReplicationFromParams{
		VolumeID: int64(volumeID),
		Cursor:   blobCursor(from),
		PageSize: blobPageSize,
	})
	for {
		if err != nil {
			return err
		}
		for _, ref := range page {
			if err := fn(ref); err != nil {
				return iterationError(err)
			}
		}
		if len(page) < blobPageSize {
			return nil
		}
		page, err = d.tx.q.ListPendingReplicationAfter(d.tx.ctx, dbsql.ListPendingReplicationAfterParams{
			VolumeID: int64(volumeID),
			Cursor:   page[len(page)-1],
			PageSize: blobPageSize,
		})
	}
}

func (d *Lookups) HasPendingReplication(volumeID int) (bool, error) {
	yes, err := d.tx.q.HasPendingReplication(d.tx.ctx, int64(volumeID))
	return yes != 0, err
}

func (d *Lookups) BlobCount() (int64, error) {
	return d.tx.q.CountBlobs(d.tx.ctx)
}

func (d *Lookups) PendingReplicationCount() (int64, error) {
	return d.tx.q.CountPendingReplication(d.tx.ctx)
}

func blobCursor(ref stotypes.BlobRef) []byte {
	if ref == nil {
		return []byte{} // An empty BLOB sorts before every valid blob ref. NULL does not compare.
	}
	return ref
}

func syncPendingReplication(tx *Tx, ref stotypes.BlobRef, before []int, after []int) error {
	for _, id := range before {
		if !slices.Contains(after, id) {
			if err := tx.q.RemovePendingReplication(tx.ctx, dbsql.RemovePendingReplicationParams{VolumeID: int64(id), Ref: ref}); err != nil {
				return err
			}
		}
	}
	for _, id := range after {
		if !slices.Contains(before, id) {
			if err := tx.q.AddPendingReplication(tx.ctx, dbsql.AddPendingReplicationParams{VolumeID: int64(id), Ref: ref}); err != nil {
				return err
			}
		}
	}
	return nil
}

func encodeBlob(blob *stotypes.Blob) dbsql.InsertBlobParams {
	var flags int64
	if blob.Referenced {
		flags |= referenced
	}
	if blob.IsCompressed {
		flags |= compressed
	}
	return dbsql.InsertBlobParams{
		Ref:            blob.Ref,
		DekID:          blob.EncryptionKeyID,
		Volumes:        packVolumes(blob.Volumes),
		PendingVolumes: packVolumes(blob.VolumesPendingReplication),
		Flags:          flags,
		Size:           int64(blob.Size),
		SizeOnDisk:     int64(blob.SizeOnDisk),
		CRC:            blob.Crc32,
	}
}

func decodeBlob(row dbsql.Blob) (*stotypes.Blob, error) {
	volumes, err := unpackVolumes(row.Volumes)
	if err != nil {
		return nil, fmt.Errorf("decode volumes for blob %x: %w", row.Ref, err)
	}
	pending, err := unpackVolumes(row.PendingVolumes)
	if err != nil {
		return nil, fmt.Errorf("decode pending volumes for blob %x: %w", row.Ref, err)
	}
	return &stotypes.Blob{
		Ref:                       row.Ref,
		EncryptionKeyID:           row.DekID,
		Volumes:                   volumes,
		VolumesPendingReplication: pending,
		Referenced:                row.Flags&referenced != 0,
		IsCompressed:              row.Flags&compressed != 0,
		Size:                      int32(row.Size),
		SizeOnDisk:                int32(row.SizeOnDisk),
		Crc32:                     row.CRC,
	}, nil
}

func packVolumes(ids []int) []byte {
	if ids == nil {
		return nil
	}
	out := make([]byte, 0, len(ids))
	for _, id := range ids {
		out = binary.AppendUvarint(out, uint64(id))
	}
	return out
}

func unpackVolumes(packed []byte) ([]int, error) {
	if packed == nil {
		return nil, nil
	}
	ids := make([]int, 0, len(packed))
	for len(packed) > 0 {
		id, n := binary.Uvarint(packed)
		if n <= 0 {
			return nil, errors.New("invalid packed volume ID")
		}
		ids = append(ids, int(id))
		packed = packed[n:]
	}
	return ids, nil
}
