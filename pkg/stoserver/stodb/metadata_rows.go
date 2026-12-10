package stodb

import (
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"time"

	"github.com/function61/varasto/pkg/stoserver/stodb/internal/dbsql"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
)

func putNode(tx *Tx, v *stotypes.Node) error {
	return tx.q.PutNode(tx.ctx, dbsql.PutNodeParams{
		ID:           v.ID,
		Addr:         v.Addr,
		Name:         v.Name,
		TLSCert:      v.TLSCert,
		SmartBackend: string(v.SmartBackend),
	})
}

func decodeNode(row dbsql.Node) (stotypes.Node, error) {
	return stotypes.Node{
		ID:           row.ID,
		Addr:         row.Addr,
		Name:         row.Name,
		TLSCert:      row.TLSCert,
		SmartBackend: stoservertypes.SmartBackend(row.SmartBackend),
	}, nil
}

func putClient(tx *Tx, v *stotypes.Client) error {
	return tx.q.PutClient(tx.ctx, dbsql.PutClientParams{
		ID:        v.ID,
		Created:   v.Created.Format(time.RFC3339Nano),
		AuthToken: v.AuthToken,
		Name:      v.Name,
	})
}

func decodeClient(row dbsql.Client) (stotypes.Client, error) {
	created, err := time.Parse(time.RFC3339Nano, row.Created)
	return stotypes.Client{
		ID:        row.ID,
		Created:   created,
		AuthToken: row.AuthToken,
		Name:      row.Name,
	}, err
}

func putKeyEncryptionKey(tx *Tx, v *stotypes.KeyEncryptionKey) error {
	return tx.q.PutKeyEncryptionKey(tx.ctx, dbsql.PutKeyEncryptionKeyParams{
		ID:          v.ID,
		Kind:        v.Kind,
		Bits:        int64(v.Bits),
		Created:     v.Created.Format(time.RFC3339Nano),
		Label:       v.Label,
		Fingerprint: v.Fingerprint,
		PublicKey:   v.PublicKey,
		PrivateKey:  v.PrivateKey,
	})
}

func decodeKeyEncryptionKey(row dbsql.KeyEncryptionKey) (stotypes.KeyEncryptionKey, error) {
	created, err := time.Parse(time.RFC3339Nano, row.Created)
	return stotypes.KeyEncryptionKey{
		ID:          row.ID,
		Kind:        row.Kind,
		Bits:        int(row.Bits),
		Created:     created,
		Label:       row.Label,
		Fingerprint: row.Fingerprint,
		PublicKey:   row.PublicKey,
		PrivateKey:  row.PrivateKey,
	}, err
}

func putReplicationPolicy(tx *Tx, v *stotypes.ReplicationPolicy) error {
	volumes, err := encodeJSON(v.DesiredVolumes)
	if err != nil {
		return err
	}
	return tx.q.PutReplicationPolicy(tx.ctx, dbsql.PutReplicationPolicyParams{
		ID:                 v.ID,
		Name:               v.Name,
		DesiredVolumesJSON: volumes,
		MinZones:           int64(v.MinZones),
	})
}

func decodeReplicationPolicy(row dbsql.ReplicationPolicy) (stotypes.ReplicationPolicy, error) {
	v := stotypes.ReplicationPolicy{ID: row.ID, Name: row.Name, MinZones: int(row.MinZones)}
	err := decodeJSON(row.DesiredVolumesJSON, &v.DesiredVolumes)
	return v, err
}

func putVolume(tx *Tx, v *stotypes.Volume) error {
	var decommissioned sql.NullString
	if v.Decommissioned != nil {
		decommissioned = sql.NullString{String: v.Decommissioned.Format(time.RFC3339Nano), Valid: true}
	}
	return tx.q.PutVolume(tx.ctx, dbsql.PutVolumeParams{
		ID:                 int64(v.ID),
		UUID:               v.UUID,
		Label:              v.Label,
		Description:        v.Description,
		Notes:              v.Notes,
		SerialNumber:       v.SerialNumber,
		Technology:         v.Technology,
		SmartID:            v.SmartID,
		SmartReport:        v.SmartReport,
		Zone:               v.Zone,
		Enclosure:          v.Enclosure,
		EnclosureSlot:      int64(v.EnclosureSlot),
		Manufactured:       v.Manufactured.Format(time.RFC3339Nano),
		WarrantyEnds:       v.WarrantyEnds.Format(time.RFC3339Nano),
		Quota:              v.Quota,
		BlobSizeTotal:      v.BlobSizeTotal,
		BlobCount:          v.BlobCount,
		Decommissioned:     decommissioned,
		DecommissionReason: v.DecommissionReason,
	})
}

func decodeVolume(row dbsql.Volume) (stotypes.Volume, error) {
	manufactured, errManufactured := time.Parse(time.RFC3339Nano, row.Manufactured)
	warrantyEnds, errWarrantyEnds := time.Parse(time.RFC3339Nano, row.WarrantyEnds)
	decommissioned, errDecommissioned := decodeOptionalTime(row.Decommissioned)
	return stotypes.Volume{
		ID:                 int(row.ID),
		UUID:               row.UUID,
		Label:              row.Label,
		Description:        row.Description,
		Notes:              row.Notes,
		SerialNumber:       row.SerialNumber,
		Technology:         row.Technology,
		SmartID:            row.SmartID,
		SmartReport:        row.SmartReport,
		Zone:               row.Zone,
		Enclosure:          row.Enclosure,
		EnclosureSlot:      int(row.EnclosureSlot),
		Manufactured:       manufactured,
		WarrantyEnds:       warrantyEnds,
		Quota:              row.Quota,
		BlobSizeTotal:      row.BlobSizeTotal,
		BlobCount:          row.BlobCount,
		Decommissioned:     decommissioned,
		DecommissionReason: row.DecommissionReason,
	}, errors.Join(errManufactured, errWarrantyEnds, errDecommissioned)
}

func putVolumeMount(tx *Tx, v *stotypes.VolumeMount) error {
	return tx.q.PutVolumeMount(tx.ctx, dbsql.PutVolumeMountParams{
		ID:         v.ID,
		Volume:     int64(v.Volume),
		Node:       v.Node,
		Driver:     string(v.Driver),
		DriverOpts: v.DriverOpts,
	})
}

func decodeVolumeMount(row dbsql.VolumeMount) (stotypes.VolumeMount, error) {
	return stotypes.VolumeMount{
		ID:         row.ID,
		Volume:     int(row.Volume),
		Node:       row.Node,
		Driver:     stoservertypes.VolumeDriverKind(row.Driver),
		DriverOpts: row.DriverOpts,
	}, nil
}

func putIntegrityVerificationJob(tx *Tx, v *stotypes.IntegrityVerificationJob) error {
	var sample sql.NullString
	if v.SampleSpecification != nil {
		sample = sql.NullString{String: *v.SampleSpecification, Valid: true}
	}
	issues := v.Issues
	if issues == nil && v.Deprecated1 != "" {
		issues = stotypes.IntegrityIssuesFromLegacyReport(v.Deprecated1)
	}
	issuesJSON, err := encodeJSON(issues)
	if err != nil {
		return err
	}
	return tx.q.PutIntegrityVerificationJob(tx.ctx, dbsql.PutIntegrityVerificationJobParams{
		ID:                   v.ID,
		Started:              v.Started.Format(time.RFC3339Nano),
		Completed:            v.Completed.Format(time.RFC3339Nano),
		SampleSpecification:  sample,
		VolumeID:             int64(v.VolumeID),
		LastCompletedBlobRef: v.LastCompletedBlobRef,
		BytesScanned:         binary.BigEndian.AppendUint64(nil, v.BytesScanned),
		BytesSkipped:         binary.BigEndian.AppendUint64(nil, v.BytesSkipped),
		ErrorsFound:          int64(len(issues)),
		IssuesJSON:           issuesJSON,
	})
}

func decodeIntegrityVerificationJob(row dbsql.IntegrityVerificationJob) (stotypes.IntegrityVerificationJob, error) {
	started, errStarted := time.Parse(time.RFC3339Nano, row.Started)
	completed, errCompleted := time.Parse(time.RFC3339Nano, row.Completed)
	var sample *string
	if row.SampleSpecification.Valid {
		sample = &row.SampleSpecification.String
	}
	var issues []stotypes.IntegrityVerificationIssue
	if err := decodeJSON(row.IssuesJSON, &issues); err != nil {
		return stotypes.IntegrityVerificationJob{}, err
	}
	if !row.IssuesJSON.Valid && row.Report != "" {
		issues = stotypes.IntegrityIssuesFromLegacyReport(row.Report)
	}
	return stotypes.IntegrityVerificationJob{
		ID:                   row.ID,
		Started:              started,
		Completed:            completed,
		SampleSpecification:  sample,
		VolumeID:             int(row.VolumeID),
		LastCompletedBlobRef: row.LastCompletedBlobRef,
		BytesScanned:         binary.BigEndian.Uint64(row.BytesScanned),
		BytesSkipped:         binary.BigEndian.Uint64(row.BytesSkipped),
		Issues:               issues,
	}, errors.Join(errStarted, errCompleted)
}

func putScheduledJob(tx *Tx, v *stotypes.ScheduledJob) error {
	params := dbsql.PutScheduledJobParams{
		ID:          v.ID,
		Kind:        string(v.Kind),
		Description: v.Description,
		Schedule:    v.Schedule,
		NextRun:     v.NextRun.Format(time.RFC3339Nano),
	}
	if v.Enabled {
		params.Enabled = 1
	}
	if v.LastRun != nil {
		params.LastRunStarted = sql.NullString{String: v.LastRun.Started.Format(time.RFC3339Nano), Valid: true}
		params.LastRunFinished = sql.NullString{String: v.LastRun.Finished.Format(time.RFC3339Nano), Valid: true}
		params.LastRunError = sql.NullString{String: v.LastRun.Error, Valid: true}
	}
	return tx.q.PutScheduledJob(tx.ctx, params)
}

func decodeScheduledJob(row dbsql.ScheduledJob) (stotypes.ScheduledJob, error) {
	nextRun, err := time.Parse(time.RFC3339Nano, row.NextRun)
	if err != nil {
		return stotypes.ScheduledJob{}, err
	}
	var lastRun *stotypes.ScheduledJobLastRun
	if row.LastRunStarted.Valid {
		started, errStarted := time.Parse(time.RFC3339Nano, row.LastRunStarted.String)
		finished, errFinished := time.Parse(time.RFC3339Nano, row.LastRunFinished.String)
		if err := errors.Join(errStarted, errFinished); err != nil {
			return stotypes.ScheduledJob{}, err
		}
		lastRun = &stotypes.ScheduledJobLastRun{Started: started, Finished: finished, Error: row.LastRunError.String}
	}
	return stotypes.ScheduledJob{
		ID:          row.ID,
		Kind:        stoservertypes.ScheduledJobKind(row.Kind),
		Description: row.Description,
		Schedule:    row.Schedule,
		Enabled:     row.Enabled != 0,
		NextRun:     nextRun,
		LastRun:     lastRun,
	}, nil
}

func putDirectory(tx *Tx, v *stotypes.Directory) error {
	legacyMetadata, err := encodeJSON(v.Deprecated1)
	if err != nil {
		return err
	}
	return tx.q.PutDirectory(tx.ctx, dbsql.PutDirectoryParams{
		ID:                 v.ID,
		Created:            v.Created.Format(time.RFC3339Nano),
		MetaCollection:     v.MetaCollection,
		Parent:             sql.NullString{String: v.Parent, Valid: v.Parent != ""},
		Name:               v.Name,
		Type:               v.Type,
		Sensitivity:        int64(v.Sensitivity),
		ReplicationPolicy:  v.ReplicationPolicy,
		LegacyMetadataJSON: legacyMetadata,
		LegacyDescription:  v.Deprecated2,
	})
}

func decodeDirectory(row dbsql.Directory) (stotypes.Directory, error) {
	created, err := time.Parse(time.RFC3339Nano, row.Created)
	if err != nil {
		return stotypes.Directory{}, err
	}
	v := stotypes.Directory{
		ID:                row.ID,
		Created:           created,
		MetaCollection:    row.MetaCollection,
		Parent:            row.Parent.String,
		Name:              row.Name,
		Type:              row.Type,
		Sensitivity:       int(row.Sensitivity),
		ReplicationPolicy: row.ReplicationPolicy,
		Deprecated2:       row.LegacyDescription,
	}
	err = decodeJSON(row.LegacyMetadataJSON, &v.Deprecated1)
	return v, err
}

func putCollection(tx *Tx, v *stotypes.Collection) error {
	encryptionKeys, err := encodeJSON(v.EncryptionKeys)
	if err != nil {
		return err
	}
	changesets, err := encodeJSON(v.Changesets)
	if err != nil {
		return err
	}
	metadata, err := encodeJSON(v.Metadata)
	if err != nil {
		return err
	}
	tags, err := encodeJSON(v.Tags)
	if err != nil {
		return err
	}
	if err := tx.q.PutCollection(tx.ctx, dbsql.PutCollectionParams{
		ID:                 v.ID,
		Created:            v.Created.Format(time.RFC3339Nano),
		Directory:          v.Directory,
		Name:               v.Name,
		Description:        v.Description,
		Sensitivity:        int64(v.Sensitivity),
		ReplicationPolicy:  v.ReplicationPolicy,
		Head:               v.Head,
		EncryptionKeysJSON: encryptionKeys,
		ChangesetsJSON:     changesets,
		MetadataJSON:       metadata,
		Rating:             int64(v.Rating),
		TagsJSON:           tags,
		GlobalVersion:      binary.BigEndian.AppendUint64(nil, v.GlobalVersion),
	}); err != nil {
		return err
	}
	if err := tx.q.ClearCollectionDEKs(tx.ctx, v.ID); err != nil {
		return err
	}
	for _, key := range v.EncryptionKeys {
		if err := tx.q.AddCollectionDEK(tx.ctx, dbsql.AddCollectionDEKParams{DekID: key.KeyID, CollectionID: v.ID}); err != nil {
			return err
		}
	}
	return nil
}

func decodeCollection(row dbsql.Collection) (stotypes.Collection, error) {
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
	err = errors.Join(
		decodeJSON(row.EncryptionKeysJSON, &v.EncryptionKeys),
		decodeJSON(row.ChangesetsJSON, &v.Changesets),
		decodeJSON(row.MetadataJSON, &v.Metadata),
		decodeJSON(row.TagsJSON, &v.Tags),
	)
	return v, err
}

func decodeOptionalTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, value.String)
	return &t, err
}

// SQL NULL preserves nil slices and maps without conflating them with empty JSON values.
func encodeJSON[T any](value T) (sql.NullString, error) {
	data, err := json.Marshal(value)
	if err != nil || string(data) == "null" {
		return sql.NullString{}, err
	}
	return sql.NullString{String: string(data), Valid: true}, nil
}

func decodeJSON[T any](value sql.NullString, dest *T) error {
	if !value.Valid {
		return nil
	}
	return json.Unmarshal([]byte(value.String), dest)
}
