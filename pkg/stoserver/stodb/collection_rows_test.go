package stodb

import (
	"errors"
	"reflect"
	"testing"

	"github.com/function61/varasto/pkg/stotypes"
)

func TestCollectionReplicationPolicyLookupSkipsHistory(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	collection := stotypes.Collection{
		ID:                "test",
		ReplicationPolicy: "default",
		Changesets:        []stotypes.CollectionChangeset{{ID: "change"}},
	}
	if err := db.Update(func(tx *Tx) error {
		return CollectionRepository.Update(&collection, tx)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.writer.Exec("UPDATE collection_changesets SET created = 'unparseable' WHERE collection_id = ?", collection.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.View(func(tx *Tx) error {
		q := Read(tx)
		policyID, err := q.CollectionReplicationPolicyID(collection.ID)
		if err != nil || policyID != collection.ReplicationPolicy {
			t.Fatalf("got policy %q, err %v; want %q", policyID, err, collection.ReplicationPolicy)
		}
		if _, err := q.CollectionReplicationPolicyID("missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing collection: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionEditsAndAppendsDoNotRewriteChangesets(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	first := stotypes.CollectionChangeset{
		ID:           "z-first",
		FilesCreated: []stotypes.File{{Path: "test.txt"}},
	}
	collection := stotypes.Collection{
		ID:         "test",
		Head:       first.ID,
		Changesets: []stotypes.CollectionChangeset{first},
	}
	if err := db.Update(func(tx *Tx) error {
		return CollectionRepository.Update(&collection, tx)
	}); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`CREATE TRIGGER forbid_history_delete BEFORE DELETE ON collection_changesets
		  BEGIN SELECT RAISE(ABORT, 'deleted an existing changeset'); END;`,
		`CREATE TRIGGER forbid_history_update BEFORE UPDATE ON collection_changesets
		  BEGIN SELECT RAISE(ABORT, 'updated an existing changeset'); END;`,
	} {
		if _, err := db.writer.Exec(query); err != nil {
			t.Fatal(err)
		}
	}

	second := stotypes.CollectionChangeset{
		ID:           "a-second",
		Parent:       first.ID,
		FilesUpdated: []stotypes.File{{Path: "test.txt", Size: 42}},
		FilesDeleted: []string{},
	}
	if err := db.Update(func(tx *Tx) error {
		v, err := Read(tx).Collection(collection.ID)
		if err != nil {
			return err
		}
		v.Tags = []string{"test"}
		if err := SaveCollectionWithoutHistory(tx, v); err != nil {
			return err
		}
		v.Changesets = append(v.Changesets, second)
		v.Head = second.ID
		v.GlobalVersion = 42
		return SaveCollectionWithAppendedChangeset(tx, v)
	}); err != nil {
		t.Fatal(err)
	}

	// A stale append at the same position must not alter the stored head.
	stale := collection
	stale.Head = "stale"
	stale.Changesets = append(stale.Changesets, stotypes.CollectionChangeset{ID: stale.Head})
	if err := db.Update(func(tx *Tx) error {
		return SaveCollectionWithAppendedChangeset(tx, &stale)
	}); err == nil {
		t.Fatal("duplicate append position accepted")
	}
	if err := db.View(func(tx *Tx) error {
		v, err := Read(tx).Collection(collection.ID)
		if err != nil {
			return err
		}
		if v.Head != second.ID || v.GlobalVersion != 42 || !reflect.DeepEqual(v.Tags, []string{"test"}) {
			t.Error("collection head or metadata did not persist")
		}
		if !reflect.DeepEqual(v.Changesets, []stotypes.CollectionChangeset{first, second}) {
			t.Error("changeset contents or order changed")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionDEKLookupUsesOrderedEnvelopes(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	keys := []stotypes.KeyEnvelope{
		{KeyID: "z", Slots: []stotypes.KeySlot{{KekFingerprint: "first"}}},
		{KeyID: "a", Slots: []stotypes.KeySlot{}},
		{KeyID: "z", Slots: nil},
	}
	collection := stotypes.Collection{ID: "test", EncryptionKeys: keys}
	checkMetadataRoundTrip(t, db, CollectionRepository, &collection)
	if err := db.View(func(tx *Tx) error {
		q := Read(tx)
		envelope, err := q.CollectionDEK(collection.ID, "z")
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(envelope, &keys[0]) {
			t.Error("lookup did not return the first matching envelope")
		}
		var ids []string
		if err := q.EachCollectionWithDEK("z", func(id string) error {
			ids = append(ids, id)
			return nil
		}); err != nil {
			return err
		}
		if !reflect.DeepEqual(ids, []string{collection.ID}) {
			t.Errorf("reverse lookup returned unexpected collections: %v", ids)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Update(func(tx *Tx) error {
		return CollectionRepository.Delete(&collection, tx)
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.View(func(tx *Tx) error {
		_, err := Read(tx).CollectionDEK(collection.ID, "z")
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("expected deleted envelope to be absent, got %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
