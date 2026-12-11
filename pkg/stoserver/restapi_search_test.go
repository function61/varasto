package stoserver

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"

	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
)

func TestSearchReadsHistoryOnlyForMatchingCollectionsThatNeedIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metadata.db")
	db, err := stodb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Update(func(tx *stodb.Tx) error {
		dir := stotypes.NewDirectory("dir", "root", "Åland directory", string(stoservertypes.DirectoryTypeGeneric))
		if err := stodb.DirectoryRepository.Update(dir, tx); err != nil {
			return err
		}
		for _, coll := range []stotypes.Collection{
			{ID: "a", Name: "Åland first", Directory: dir.ID, Description: "first description"},
			{ID: "z", Name: "ÅLAND last", Directory: dir.ID, Description: "last description"},
			{ID: "broken", Name: "Unreadable history", Directory: dir.ID, Changesets: []stotypes.CollectionChangeset{{ID: "change"}}},
			{ID: "literal", Name: "Literal %_ characters", Directory: dir.ID},
		} {
			if err := stodb.CollectionRepository.Update(&coll, tx); err != nil {
				return err
			}
		}
		// Exercise a search spanning more than one page of matches.
		for i := 0; i < 40; i++ {
			coll := &stotypes.Collection{ID: fmt.Sprintf("filler-%02d", i), Name: "Filler", Directory: dir.ID}
			if err := stodb.SaveCollectionWithoutHistory(tx, coll); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Any attempt to decode this collection's history will fail.
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = writer.Exec("UPDATE collection_changesets SET created = 'unparseable' WHERE collection_id = 'broken'")
	if err := errors.Join(err, writer.Close()); err != nil {
		t.Fatal(err)
	}

	h := &handlers{db: db}
	req := httptest.NewRequest(http.MethodGet, "/?q=%C3%85LaNd", nil)
	resp := httptest.NewRecorder()
	names := h.SearchCollections(nil, resp, req)
	want := []stoservertypes.CollectionSearchResult{
		{ID: "a", Name: "Åland first"},
		{ID: "z", Name: "ÅLAND last"},
	}
	if names == nil || !slices.Equal(*names, want) {
		t.Fatalf("collection search: got %v, response %s", names, resp.Body.String())
	}

	resp = httptest.NewRecorder()
	results := h.Search(nil, resp, req)
	if results == nil || len(*results) != 3 {
		t.Fatalf("general search: got %v, response %s", results, resp.Body.String())
	}
	if hit := (*results)[0].Directory; hit == nil || hit.Directory.Directory.Id != "dir" {
		t.Fatalf("expected the directory match first, got %+v", (*results)[0])
	}
	for i, description := range []string{"first description", "last description"} {
		hit := (*results)[i+1].Collection
		if hit == nil || hit.Id != want[i].ID || hit.Description != description {
			t.Errorf("general search match %d: got %+v", i, hit)
		}
	}

	resp = httptest.NewRecorder()
	names = h.SearchCollections(nil, resp, httptest.NewRequest(http.MethodGet, "/?q=%C3%A5land", nil))
	if names == nil || len(*names) != 0 {
		t.Fatalf("collection search should fold only ASCII case: got %v, response %s", names, resp.Body.String())
	}

	resp = httptest.NewRecorder()
	names = h.SearchCollections(nil, resp, httptest.NewRequest(http.MethodGet, "/?q=UNREADABLE", nil))
	if names == nil || len(*names) != 1 || (*names)[0].ID != "broken" {
		t.Fatalf("name-only search should not decode matching history: got %v, response %s", names, resp.Body.String())
	}

	resp = httptest.NewRecorder()
	names = h.SearchCollections(nil, resp, httptest.NewRequest(http.MethodGet, "/?q=FILLER", nil))
	if names == nil || len(*names) != 40 {
		t.Fatalf("expected 40 matches across multiple pages, got %v; response %s", names, resp.Body.String())
	}
	for i, hit := range *names {
		if hit.ID != fmt.Sprintf("filler-%02d", i) {
			t.Errorf("match %d: unexpected ID %q", i, hit.ID)
		}
	}

	resp = httptest.NewRecorder()
	names = h.SearchCollections(nil, resp, httptest.NewRequest(http.MethodGet, "/?q=%25_", nil))
	if names == nil || len(*names) != 1 || (*names)[0].ID != "literal" {
		t.Fatalf("%% and _ should be literal: got %v, response %s", names, resp.Body.String())
	}
}
