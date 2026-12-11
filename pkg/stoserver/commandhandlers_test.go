package stoserver

import (
	"path/filepath"
	"testing"

	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
)

func TestSiblingNamesAreExactAndShared(t *testing.T) {
	db, err := stodb.Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Update(func(tx *stodb.Tx) error {
		dir := stotypes.NewDirectory("child", "root", "Shared", string(stoservertypes.DirectoryTypeGeneric))
		if err := stodb.DirectoryRepository.Update(dir, tx); err != nil {
			return err
		}
		for _, coll := range []stotypes.Collection{
			{ID: "duplicate", Directory: "root", Name: "Shared"},
			{ID: "collection", Directory: "root", Name: "Åland"},
			{ID: "nested", Directory: dir.ID, Name: "Nested"},
		} {
			if err := stodb.SaveCollectionWithoutHistory(tx, &coll); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name   string
		parent string
		want   string
	}{
		{name: "Shared", parent: "root", want: "directory Shared already exists as a sibling"},
		{name: "Åland", parent: "root", want: "collection Åland already exists as a sibling"},
		{name: "åland", parent: "root"},
		{name: "Nested", parent: "root"},
		{name: "Nested", parent: "child", want: "collection Nested already exists as a sibling"},
		{name: "root", parent: ""},
	} {
		err := db.View(func(tx *stodb.Tx) error {
			return validateUniqueNameWithinSiblings(tt.parent, tt.name, tx)
		})
		if (tt.want == "" && err != nil) || (tt.want != "" && (err == nil || err.Error() != tt.want)) {
			t.Errorf("name %q in %q: got %v, want %q", tt.name, tt.parent, err, tt.want)
		}
	}
}
