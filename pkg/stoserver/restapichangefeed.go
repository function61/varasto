package stoserver

import (
	"net/http"
	"strconv"

	"github.com/function61/gokit/net/http/httpauth"
	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
)

func (h *handlers) CollectionChangefeed(rctx *httpauth.RequestContext, w http.ResponseWriter, r *http.Request) *[]stoservertypes.CollectionChangefeedItem {
	//nolint:unparam // false positive for this pattern
	httpErr := func(err error, errCode int) *[]stoservertypes.CollectionChangefeedItem { // shorthand
		http.Error(w, err.Error(), errCode)
		return nil
	}

	cursor, err := func() (uint64, error) {
		after := r.URL.Query().Get("after")
		if after != "" {
			return strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		} else {
			return 0, nil // just start from beginning
		}
	}()
	if err != nil {
		return httpErr(err, http.StatusBadRequest)
	}

	tx, rollback, err := readTx(h.db)
	if err != nil {
		return httpErr(err, http.StatusInternalServerError)
	}
	defer rollback()

	changes, err := stodb.Read(tx).CollectionChanges(cursor, 50)
	if err != nil {
		return httpErr(err, http.StatusInternalServerError)
	}
	results := make([]stoservertypes.CollectionChangefeedItem, 0, len(changes))
	for _, change := range changes {
		results = append(results, stoservertypes.CollectionChangefeedItem{
			Cursor:       strconv.FormatUint(change.Version, 10),
			CollectionId: change.ID,
		})
	}

	return &results
}
