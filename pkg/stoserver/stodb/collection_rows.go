package stodb

import (
	"encoding/binary"
	"errors"
	"time"

	"github.com/function61/varasto/pkg/stoserver/stodb/internal/dbsql"
	"github.com/function61/varasto/pkg/stotypes"
)

// Pass a new or fully loaded collection; the supplied keys replace the stored
// set. Existing changeset rows are left untouched.
func SaveCollectionWithoutHistory(tx *Tx, v *stotypes.Collection) error {
	metadata, err := encodeJSON(v.Metadata)
	if err != nil {
		return err
	}
	tags, err := encodeJSON(v.Tags)
	if err != nil {
		return err
	}
	if err := tx.q.PutCollection(tx.ctx, dbsql.PutCollectionParams{
		ID:                    v.ID,
		Created:               v.Created.Format(time.RFC3339Nano),
		Directory:             v.Directory,
		Name:                  v.Name,
		Description:           v.Description,
		Sensitivity:           int64(v.Sensitivity),
		ReplicationPolicy:     v.ReplicationPolicy,
		Head:                  v.Head,
		EncryptionKeysPresent: sqliteBool(v.EncryptionKeys != nil),
		ChangesetsPresent:     sqliteBool(v.Changesets != nil),
		MetadataJSON:          metadata,
		Rating:                int64(v.Rating),
		TagsJSON:              tags,
		GlobalVersion:         binary.BigEndian.AppendUint64(nil, v.GlobalVersion),
	}); err != nil {
		return err
	}
	if err := tx.q.TrimCollectionDEKs(tx.ctx, dbsql.TrimCollectionDEKsParams{
		CollectionID: v.ID,
		Keep:         int64(len(v.EncryptionKeys)),
	}); err != nil {
		return err
	}
	for position, envelope := range v.EncryptionKeys {
		slots, err := encodeJSON(envelope.Slots)
		if err != nil {
			return err
		}
		if err := tx.q.PutCollectionDEK(tx.ctx, dbsql.PutCollectionDEKParams{
			CollectionID: v.ID,
			Position:     int64(position),
			DekID:        envelope.KeyID,
			SlotsJSON:    slots,
		}); err != nil {
			return err
		}
	}
	return nil
}

// The last changeset must match the new head. Both are saved in the caller's
// transaction without rewriting earlier changesets.
func SaveCollectionWithAppendedChangeset(tx *Tx, v *stotypes.Collection) error {
	last := len(v.Changesets) - 1
	if last < 0 || v.Head != v.Changesets[last].ID {
		return errors.New("collection head does not identify an appended changeset")
	}
	if err := SaveCollectionWithoutHistory(tx, v); err != nil {
		return err
	}
	return addCollectionChangeset(tx, v.ID, last, v.Changesets[last])
}

// The offline converter writes full snapshots, including history. Server
// mutations save metadata or append a single changeset instead.
func putCollection(tx *Tx, v *stotypes.Collection) error {
	if err := SaveCollectionWithoutHistory(tx, v); err != nil {
		return err
	}
	if err := tx.q.ClearCollectionChangesets(tx.ctx, v.ID); err != nil {
		return err
	}
	for position, changeset := range v.Changesets {
		if err := addCollectionChangeset(tx, v.ID, position, changeset); err != nil {
			return err
		}
	}
	return nil
}

func decodeCollection(tx *Tx, row dbsql.Collection) (stotypes.Collection, error) {
	created, err := time.Parse(time.RFC3339Nano, row.Created)
	if err != nil {
		return stotypes.Collection{}, err
	}
	v := stotypes.Collection{
		ID:                row.ID,
		Created:           created,
		Directory:         row.Directory,
		Name:              row.Name,
		Description:       row.Description,
		Sensitivity:       int(row.Sensitivity),
		ReplicationPolicy: row.ReplicationPolicy,
		Head:              row.Head,
		Rating:            int(row.Rating),
		GlobalVersion:     binary.BigEndian.Uint64(row.GlobalVersion),
	}
	if err := errors.Join(decodeJSON(row.MetadataJSON, &v.Metadata), decodeJSON(row.TagsJSON, &v.Tags)); err != nil {
		return v, err
	}
	if row.EncryptionKeysPresent != 0 {
		keys, err := tx.q.ListCollectionDEKs(tx.ctx, v.ID)
		if err != nil {
			return v, err
		}
		v.EncryptionKeys = make([]stotypes.KeyEnvelope, len(keys))
		for i, key := range keys {
			v.EncryptionKeys[i], err = decodeCollectionDEK(key)
			if err != nil {
				return v, err
			}
		}
	}
	if row.ChangesetsPresent != 0 {
		changesets, err := tx.q.ListCollectionChangesets(tx.ctx, v.ID)
		if err != nil {
			return v, err
		}
		v.Changesets = make([]stotypes.CollectionChangeset, len(changesets))
		for i, changeset := range changesets {
			v.Changesets[i], err = decodeCollectionChangeset(changeset)
			if err != nil {
				return v, err
			}
		}
	}
	return v, nil
}

func decodeCollectionDEK(row dbsql.CollectionDek) (stotypes.KeyEnvelope, error) {
	key := stotypes.KeyEnvelope{KeyID: row.DekID}
	err := decodeJSON(row.SlotsJSON, &key.Slots)
	return key, err
}

func addCollectionChangeset(tx *Tx, collectionID string, position int, changeset stotypes.CollectionChangeset) error {
	created, err := encodeJSON(changeset.FilesCreated)
	if err != nil {
		return err
	}
	updated, err := encodeJSON(changeset.FilesUpdated)
	if err != nil {
		return err
	}
	deleted, err := encodeJSON(changeset.FilesDeleted)
	if err != nil {
		return err
	}
	return tx.q.AddCollectionChangeset(tx.ctx, dbsql.AddCollectionChangesetParams{
		CollectionID:     collectionID,
		Position:         int64(position),
		ID:               changeset.ID,
		Parent:           changeset.Parent,
		Created:          changeset.Created.Format(time.RFC3339Nano),
		FilesCreatedJSON: created,
		FilesUpdatedJSON: updated,
		FilesDeletedJSON: deleted,
	})
}

func decodeCollectionChangeset(row dbsql.CollectionChangeset) (stotypes.CollectionChangeset, error) {
	created, err := time.Parse(time.RFC3339Nano, row.Created)
	if err != nil {
		return stotypes.CollectionChangeset{}, err
	}
	v := stotypes.CollectionChangeset{ID: row.ID, Parent: row.Parent, Created: created}
	err = errors.Join(
		decodeJSON(row.FilesCreatedJSON, &v.FilesCreated),
		decodeJSON(row.FilesUpdatedJSON, &v.FilesUpdated),
		decodeJSON(row.FilesDeletedJSON, &v.FilesDeleted),
	)
	return v, err
}
