package stoserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"sync/atomic"
	"time"

	"github.com/function61/gokit/mime"
	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
	"go.etcd.io/bbolt"
)

func panicIfError(err error) {
	if err != nil {
		panic(err)
	}
}

func ignoreError(err error) {}

var bearerRe = regexp.MustCompile("^Bearer (.+)")

func authenticate(serverConfig *ServerConfig, w http.ResponseWriter, r *http.Request) bool {
	match := bearerRe.FindStringSubmatch(r.Header.Get("Authorization"))

	if match != nil {
		if _, tokenAllowed := serverConfig.ClientsAuthTokens[match[1]]; tokenAllowed {
			return true
		}
	}

	http.Error(w, "missing or incorrect Authorization header", http.StatusForbidden)
	return false
}

func outJSON(w http.ResponseWriter, out any) error {
	w.Header().Set("Content-Type", "application/json")

	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(out)
}

func collectionHasChangesetID(id string, coll *stotypes.Collection) bool {
	for _, changeset := range coll.Changesets {
		if changeset.ID == id {
			return true
		}
	}

	return false
}

func missingFromLeftHandSide(lhs []int, rhs []int) []int {
	missing := []int{}

	for _, item := range rhs {
		if !slices.Contains(lhs, item) {
			missing = append(missing, item)
		}
	}

	return missing
}

func contentTypeForFilename(path string) string {
	ext := filepath.Ext(path)

	// works with uppercase extensions as well
	return mime.TypeByExtension(ext, mime.OctetStream)
}

func parseStringBool(serialized string) (bool, error) {
	switch serialized {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf(`parseStringBool: expected "true" or "false"; got "%s"`, serialized)
	}
}

type nonBlockingLock struct {
	// same could be done with a buffered channel, but we'd need to do ..New()
	// and this design lets us benefit from zero value
	locked int32
}

func (b *nonBlockingLock) TryLock() (bool, func()) {
	if atomic.CompareAndSwapInt32(&b.locked, 0, 1) {
		return true, func() {
			if !atomic.CompareAndSwapInt32(&b.locked, 1, 0) {
				panic("we should have had exclusive access")
			}
		}
	} else {
		return false, func() { panic("should not be called") }
	}
}

func readTx(db *bbolt.DB) (*bbolt.Tx, func(), error) {
	tx, err := db.Begin(false)
	if err != nil {
		return nil, nil, err
	}

	return tx, func() {
		ignoreError(tx.Rollback())
	}, nil
}

func systemInstalledTimestamp(tx *bbolt.Tx) (time.Time, error) {
	rootDir := stotypes.Directory{}
	if err := stodb.DirectoryRepository.OpenByPrimaryKey([]byte(stoservertypes.RootFolderId), &rootDir, tx); err != nil {
		return time.Time{}, err
	}
	return rootDir.Created, nil
}

type teeHandler struct {
	inner slog.Handler
	cb    func(record slog.Record)
}

var _ slog.Handler = (*teeHandler)(nil)

func (t *teeHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return t.inner.Enabled(ctx, level)
}

func (t *teeHandler) Handle(ctx context.Context, record slog.Record) error {
	t.cb(record)
	return t.inner.Handle(ctx, record)
}

func (t *teeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &teeHandler{
		inner: t.inner.WithAttrs(attrs),
		cb:    t.cb,
	}
}

func (t *teeHandler) WithGroup(name string) slog.Handler {
	return &teeHandler{
		inner: t.inner.WithGroup(name),
		cb:    t.cb,
	}
}
