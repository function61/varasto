package stodb

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/function61/varasto/pkg/stoserver/stodb/internal/dbsql"
	"github.com/function61/varasto/pkg/stotypes"
)

var ErrStopIteration = errors.New("stop database iteration")

// Keep large collection histories out of memory except for a small page.
const metadataPageSize = 32

var NodeRepository = newMetadataRepository("",
	func(v *stotypes.Node) string { return v.ID },
	(*dbsql.Queries).GetNode, (*dbsql.Queries).DeleteNode, (*dbsql.Queries).ListNodes, putNode, decodeNode)

var ClientRepository = newMetadataRepository("",
	func(v *stotypes.Client) string { return v.ID },
	(*dbsql.Queries).GetClient, (*dbsql.Queries).DeleteClient, (*dbsql.Queries).ListClients, putClient, decodeClient)

var KeyEncryptionKeyRepository = newMetadataRepository("",
	func(v *stotypes.KeyEncryptionKey) string { return v.ID },
	(*dbsql.Queries).GetKeyEncryptionKey, (*dbsql.Queries).DeleteKeyEncryptionKey, (*dbsql.Queries).ListKeyEncryptionKeys,
	putKeyEncryptionKey, decodeKeyEncryptionKey)

var ReplicationPolicyRepository = newMetadataRepository("",
	func(v *stotypes.ReplicationPolicy) string { return v.ID },
	(*dbsql.Queries).GetReplicationPolicy, (*dbsql.Queries).DeleteReplicationPolicy, (*dbsql.Queries).ListReplicationPolicies,
	putReplicationPolicy, decodeReplicationPolicy)

var VolumeMountRepository = newMetadataRepository("",
	func(v *stotypes.VolumeMount) string { return v.ID },
	(*dbsql.Queries).GetVolumeMount, (*dbsql.Queries).DeleteVolumeMount, (*dbsql.Queries).ListVolumeMounts,
	putVolumeMount, decodeVolumeMount)

var IntegrityVerificationJobRepository = newMetadataRepository("",
	func(v *stotypes.IntegrityVerificationJob) string { return v.ID },
	(*dbsql.Queries).GetIntegrityVerificationJob, (*dbsql.Queries).DeleteIntegrityVerificationJob, (*dbsql.Queries).ListIntegrityVerificationJobs,
	putIntegrityVerificationJob, decodeIntegrityVerificationJob)

var ScheduledJobRepository = newMetadataRepository("",
	func(v *stotypes.ScheduledJob) string { return v.ID },
	(*dbsql.Queries).GetScheduledJob, (*dbsql.Queries).DeleteScheduledJob, (*dbsql.Queries).ListScheduledJobs,
	putScheduledJob, decodeScheduledJob)

var VolumeRepository = newMetadataRepository(int64(math.MinInt64),
	func(v *stotypes.Volume) int64 { return int64(v.ID) },
	(*dbsql.Queries).GetVolume, (*dbsql.Queries).DeleteVolume, (*dbsql.Queries).ListVolumes, putVolume, decodeVolume)

var DirectoryRepository = newMetadataRepository("",
	func(v *stotypes.Directory) string { return v.ID },
	(*dbsql.Queries).GetDirectory, (*dbsql.Queries).DeleteDirectory, (*dbsql.Queries).ListDirectories,
	putDirectory, decodeDirectory)

var CollectionRepository = newMetadataRepository("",
	func(v *stotypes.Collection) string { return v.ID },
	(*dbsql.Queries).GetCollection, (*dbsql.Queries).DeleteCollection, (*dbsql.Queries).ListCollections,
	putCollection, decodeCollection)

type Lookups struct {
	tx *Tx
}

func Read(tx *Tx) *Lookups { return &Lookups{tx: tx} }

func (d *Lookups) Node(id string) (*stotypes.Node, error) {
	return NodeRepository.load(d.tx, id)
}

func (d *Lookups) Directory(id string) (*stotypes.Directory, error) {
	return DirectoryRepository.load(d.tx, id)
}

func (d *Lookups) Collection(id string) (*stotypes.Collection, error) {
	return CollectionRepository.load(d.tx, id)
}

func (d *Lookups) CollectionReplicationPolicyID(id string) (string, error) {
	return d.tx.q.GetCollectionReplicationPolicyID(d.tx.ctx, id)
}

func (d *Lookups) ScheduledJob(id string) (*stotypes.ScheduledJob, error) {
	return ScheduledJobRepository.load(d.tx, id)
}

func (d *Lookups) Volume(id int) (*stotypes.Volume, error) {
	return VolumeRepository.load(d.tx, int64(id))
}

func (d *Lookups) VolumeMount(id string) (*stotypes.VolumeMount, error) {
	return VolumeMountRepository.load(d.tx, id)
}

func (d *Lookups) ReplicationPolicy(id string) (*stotypes.ReplicationPolicy, error) {
	return ReplicationPolicyRepository.load(d.tx, id)
}

// Return the name of the policy with the lowest matching ID, or nil if none targets the volume.
func (d *Lookups) ReplicationPolicyNameForVolume(volumeID int) (*string, error) {
	name, err := d.tx.q.FirstReplicationPolicyNameForVolume(d.tx.ctx, int64(volumeID))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &name, nil
}

func (d *Lookups) IntegrityVerificationJob(id string) (*stotypes.IntegrityVerificationJob, error) {
	return IntegrityVerificationJobRepository.load(d.tx, id)
}

func (d *Lookups) SubDirectories(parent string) ([]stotypes.Directory, error) {
	results := []stotypes.Directory{}
	err := DirectoryRepository.each(d.tx, "", func(after string) ([]dbsql.Directory, error) {
		return d.tx.q.ListSubdirectories(d.tx.ctx, dbsql.ListSubdirectoriesParams{
			Parent:   sql.NullString{String: parent, Valid: parent != ""},
			Cursor:   after,
			PageSize: metadataPageSize,
		})
	}, func(v *stotypes.Directory) error {
		results = append(results, *v)
		return nil
	})
	return results, err
}

func (d *Lookups) DirectoryNameExists(parent string, name string) (bool, error) {
	exists, err := d.tx.q.DirectoryNameExists(d.tx.ctx, dbsql.DirectoryNameExistsParams{
		Parent: sql.NullString{String: parent, Valid: parent != ""},
		Name:   name,
	})
	return exists != 0, err
}

func (d *Lookups) CollectionsByDirectory(directory string) ([]stotypes.Collection, error) {
	results := []stotypes.Collection{}
	err := CollectionRepository.each(d.tx, "", func(after string) ([]dbsql.Collection, error) {
		return d.tx.q.CollectionsInDirectory(d.tx.ctx, dbsql.CollectionsInDirectoryParams{
			Directory: directory,
			Cursor:    after,
			PageSize:  metadataPageSize,
		})
	}, func(v *stotypes.Collection) error {
		results = append(results, *v)
		return nil
	})
	return results, err
}

func (d *Lookups) CollectionNameExists(directory string, name string) (bool, error) {
	exists, err := d.tx.q.CollectionNameExists(d.tx.ctx, dbsql.CollectionNameExistsParams{
		Directory: directory,
		Name:      name,
	})
	return exists != 0, err
}

func (d *Lookups) EachMatchingCollectionName(query string, fn func(id string, name string) error) error {
	after := ""
	for {
		rows, err := d.tx.q.SearchCollectionNames(d.tx.ctx, dbsql.SearchCollectionNamesParams{
			Cursor:   after,
			Query:    query,
			PageSize: metadataPageSize,
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := fn(row.ID, row.Name); err != nil {
				return iterationError(err)
			}
			after = row.ID
		}
		if len(rows) < metadataPageSize {
			return nil
		}
	}
}

func (d *Lookups) EachCollectionWithDEK(dekID string, fn func(id string) error) error {
	after := ""
	for {
		ids, err := d.tx.q.CollectionsWithDEK(d.tx.ctx, dbsql.CollectionsWithDEKParams{
			DekID:    dekID,
			Cursor:   after,
			PageSize: metadataPageSize,
		})
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := fn(id); err != nil {
				return iterationError(err)
			}
			after = id
		}
		if len(ids) < metadataPageSize {
			return nil
		}
	}
}

func (d *Lookups) CollectionDEK(collectionID string, dekID string) (*stotypes.KeyEnvelope, error) {
	row, err := d.tx.q.GetCollectionDEK(d.tx.ctx, dbsql.GetCollectionDEKParams{
		CollectionID: collectionID,
		DekID:        dekID,
	})
	if err != nil {
		return nil, err
	}
	envelope, err := decodeCollectionDEK(row)
	if err != nil {
		return nil, err
	}
	return &envelope, nil
}

func (d *Lookups) CollectionChanges(after uint64, limit int64) ([]CollectionChange, error) {
	rows, err := d.tx.q.CollectionChangesAfter(d.tx.ctx, dbsql.CollectionChangesAfterParams{
		Cursor:   binary.BigEndian.AppendUint64(nil, after),
		PageSize: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]CollectionChange, 0, len(rows))
	for _, row := range rows {
		out = append(out, CollectionChange{ID: row.ID, Version: binary.BigEndian.Uint64(row.GlobalVersion)})
	}
	return out, nil
}

type CollectionChange struct {
	ID      string
	Version uint64
}

// The repository adapter uses sqlc row types for reads and iterates in bounded pages.
type metadataRepository[T any, K ~string | ~int64, Row any] struct {
	id     func(v *T) K
	start  K
	get    func(q *dbsql.Queries, ctx context.Context, id K) (Row, error)
	delete func(q *dbsql.Queries, ctx context.Context, id K) (sql.Result, error)
	put    func(tx *Tx, v *T) error
	list   func(tx *Tx, after K) ([]Row, error)
	decode func(tx *Tx, row Row) (T, error)
}

func newMetadataRepository[T any, K ~string | ~int64, Row any, L ~struct {
	Cursor   K
	PageSize int64
}](
	start K,
	id func(v *T) K,
	get func(q *dbsql.Queries, ctx context.Context, id K) (Row, error),
	deleteRow func(q *dbsql.Queries, ctx context.Context, id K) (sql.Result, error),
	list func(q *dbsql.Queries, ctx context.Context, arg L) ([]Row, error),
	put func(tx *Tx, v *T) error,
	decode func(tx *Tx, row Row) (T, error),
) metadataRepository[T, K, Row] {
	return metadataRepository[T, K, Row]{
		start:  start,
		id:     id,
		get:    get,
		delete: deleteRow,
		put:    put,
		list: func(tx *Tx, after K) ([]Row, error) {
			return list(tx.q, tx.ctx, L{Cursor: after, PageSize: metadataPageSize})
		},
		decode: decode,
	}
}

func (r metadataRepository[T, K, Row]) load(tx *Tx, id K) (*T, error) {
	row, err := r.get(tx.q, tx.ctx, id)
	if err != nil {
		return nil, err
	}
	result, err := r.decode(tx, row)
	if err != nil {
		return nil, fmt.Errorf("decode record %v: %w", id, err)
	}
	return &result, nil
}

func (r metadataRepository[T, K, Row]) Update(record *T, tx *Tx) error {
	return r.put(tx, record)
}

func (r metadataRepository[T, K, Row]) Delete(record *T, tx *Tx) error {
	res, err := r.delete(tx.q, tx.ctx, r.id(record))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func (r metadataRepository[T, K, Row]) Each(fn func(record any) error, tx *Tx) error {
	return r.each(tx, r.start, func(after K) ([]Row, error) {
		return r.list(tx, after)
	}, func(record *T) error { return fn(record) })
}

func (r metadataRepository[T, K, Row]) each(tx *Tx, after K, page func(after K) ([]Row, error), fn func(record *T) error) error {
	for {
		// Read and close the page before invoking callbacks. Some callbacks
		// update the same table in the current transaction.
		rows, err := page(after)
		if err != nil {
			return err
		}
		for _, row := range rows {
			value, err := r.decode(tx, row)
			if err != nil {
				return err
			}
			after = r.id(&value)
			if err := fn(&value); err != nil {
				return iterationError(err)
			}
		}
		if len(rows) < metadataPageSize {
			return nil
		}
	}
}

func Appender[T any](slice *[]T) func(record any) error {
	return func(record any) error {
		*slice = append(*slice, *record.(*T))
		return nil
	}
}

func iterationError(err error) error {
	if errors.Is(err, ErrStopIteration) {
		return nil
	}
	return err
}
