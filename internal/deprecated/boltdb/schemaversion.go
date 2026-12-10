package boltdb

import (
	"encoding/binary"
	"fmt"

	"github.com/function61/varasto/internal/deprecated/blorm"
	"go.etcd.io/bbolt"
)

const (
	CurrentSchemaVersion = 8
)

var (
	metaBucketKey    = []byte("_meta")
	schemaVersionKey = []byte("schemaVersion")
)

// returns blorm.ErrBucketNotFound if version not found
func ReadSchemaVersion(tx *bbolt.Tx) (uint32, error) {
	metaBucket := tx.Bucket(metaBucketKey)
	if metaBucket == nil {
		return 0, blorm.ErrBucketNotFound
	}

	version := metaBucket.Get(schemaVersionKey)
	if len(version) != 4 {
		return 0, fmt.Errorf("invalid Bolt schema version (expected 4 bytes, got %d)", len(version))
	}
	schemaVersionInDB := binary.LittleEndian.Uint32(version)
	return schemaVersionInDB, nil
}

func WriteSchemaVersion(version uint32, tx *bbolt.Tx) error {
	metaBucket, err := tx.CreateBucketIfNotExists(metaBucketKey)
	if err != nil {
		return err
	}

	schemaVersionInDB := make([]byte, 4)
	binary.LittleEndian.PutUint32(schemaVersionInDB, version)

	return metaBucket.Put(schemaVersionKey, schemaVersionInDB)
}
