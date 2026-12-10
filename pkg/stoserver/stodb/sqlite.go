package stodb

import (
	"context"
	"database/sql"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/function61/varasto/pkg/stoserver/stodb/internal/dbsql"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const (
	initialMigrationFile = "00001_initial.sql"
	applicationID        = 0x53544f31 // "STO1"
)

var ErrNotFound = sql.ErrNoRows

type DB struct {
	reader *sql.DB
	writer *sql.DB
}

type Tx struct {
	sql      *sql.Tx
	q        *dbsql.Queries
	ctx      context.Context
	writable bool
	prepared bool
}

func Open(location string) (*DB, error) {
	return OpenContext(context.Background(), location)
}

func OpenContext(ctx context.Context, location string) (*DB, error) {
	return open(ctx, location, func(tx *Tx) error {
		_, err := seedInitialData(tx)
		return err
	})
}

// Create the schema without seeding a server identity.
// The converter must fill and validate the staging database before publishing it.
func OpenForConversion(ctx context.Context, location string) (*DB, error) {
	return open(ctx, location, nil)
}

func open(ctx context.Context, location string, seed func(*Tx) error) (*DB, error) {
	if location == "" {
		return nil, errors.New("metadata database path is empty")
	}
	path, err := filepath.Abs(location)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	created, err := reserveDatabaseFile(path)
	if err != nil {
		return nil, err
	}
	if !created {
		if seed == nil {
			return nil, errors.New("conversion requires a new metadata database")
		}
		if err := checkDatabaseHeader(path); err != nil {
			return nil, err
		}
	}

	var filePragmas []string
	if created {
		// Stamp the reserved file before Goose runs so a failed initial
		// migration can be retried without accepting an unrelated database.
		filePragmas = append(filePragmas, fmt.Sprintf("application_id(%d)", applicationID))
	}
	writer, err := sql.Open("sqlite", sqliteURI(path, false, filePragmas...))
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	db := &DB{writer: writer}
	if err := db.start(ctx, path, created, seed); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open metadata database %q: %w", path, err)
	}
	return db, nil
}

func (db *DB) start(ctx context.Context, path string, created bool, seed func(*Tx) error) error {
	if !created {
		// Check before opening the writer: its DSN enables WAL.
		reader, err := sql.Open("sqlite", sqliteURI(path, true))
		if err != nil {
			return err
		}
		id, queryErr := dbsql.New(reader).ApplicationID(ctx)
		closeErr := reader.Close()
		if err := errors.Join(queryErr, closeErr); err != nil {
			return err
		}
		if id != applicationID {
			return errors.New("not a Varasto SQLite database")
		}
	}
	migrationFS, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return err
	}
	if err := migrate(ctx, db.writer, migrationFS, seed); err != nil {
		return fmt.Errorf("apply SQLite migrations: %w", err)
	}
	db.reader, err = sql.Open("sqlite", sqliteURI(path, true))
	if err != nil {
		return err
	}
	// Each connection has its own page cache. Limit idle readers without
	// deadlocking callers that need another read scope before releasing one.
	db.reader.SetMaxIdleConns(2)
	return db.reader.PingContext(ctx)
}

func migrate(ctx context.Context, writer *sql.DB, migrationFS fs.FS, seed func(*Tx) error) error {
	initialSQL, err := fs.ReadFile(migrationFS, initialMigrationFile)
	if err != nil {
		return err
	}
	initial := goose.NewGoMigration(1, &goose.GoFunc{
		RunTx: func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(initialSQL)); err != nil {
				return fmt.Errorf("create initial schema: %w", err)
			}
			if seed != nil {
				return seed(newTx(ctx, tx, true))
			}
			return nil
		},
	}, nil)
	provider, err := goose.NewProvider(goose.DialectSQLite3, writer, migrationFS,
		goose.WithDisableGlobalRegistry(true),
		goose.WithGoMigrations(initial),
		// The Go wrapper already owns version 1 and runs this SQL itself.
		goose.WithExcludeNames([]string{initialMigrationFile}),
	)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

func (db *DB) Close() error {
	var errs []error
	if db.reader != nil {
		errs = append(errs, db.reader.Close())
	}
	// Closing the final (writer) handle lets SQLite checkpoint its WAL.
	errs = append(errs, db.writer.Close())
	return errors.Join(errs...)
}

func (db *DB) Begin(writable bool) (*Tx, error) {
	return db.BeginContext(context.Background(), writable)
}

func (db *DB) BeginContext(ctx context.Context, writable bool) (*Tx, error) {
	pool := db.reader
	if writable {
		pool = db.writer
	}
	sqlTx, err := pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: !writable})
	if err != nil {
		return nil, err
	}
	return newTx(ctx, sqlTx, writable), nil
}

func newTx(ctx context.Context, tx *sql.Tx, writable bool) *Tx {
	return &Tx{
		sql:      tx,
		q:        dbsql.New(tx),
		ctx:      ctx,
		writable: writable,
	}
}

// Prepare queries once on the transaction itself. Binding
// pool-level statements with Tx.StmtContext on each sqlc call would retain
// a statement wrapper per row until commit on very large transactions.
func (db *DB) BeginBulk(ctx context.Context) (*Tx, error) {
	tx, err := db.BeginContext(ctx, true)
	if err != nil {
		return nil, err
	}
	if err := tx.prepare(); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func (tx *Tx) prepare() error {
	if tx.prepared {
		return nil
	}
	queries, err := dbsql.Prepare(tx.ctx, tx.sql)
	if err != nil {
		return err
	}
	tx.q = queries
	tx.prepared = true
	return nil
}

func (db *DB) Update(fn func(tx *Tx) error) error {
	tx, err := db.Begin(true)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) View(fn func(tx *Tx) error) error {
	tx, err := db.Begin(false)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	return fn(tx)
}

func (tx *Tx) Commit() error   { return tx.sql.Commit() }
func (tx *Tx) Rollback() error { return tx.sql.Rollback() }

func (tx *Tx) CheckDatabase() error {
	result, err := tx.q.CheckDatabase(tx.ctx)
	if err != nil {
		return err
	}
	if len(result) != 1 || result[0] != "ok" {
		return fmt.Errorf("SQLite quick_check: %v", result)
	}
	return nil
}

func sqliteURI(path string, readOnly bool, filePragmas ...string) string {
	path = filepath.ToSlash(path)
	if path[0] != '/' {
		path = "/" + path // drive-letter paths on Windows
	}
	settings := url.Values{
		"_pragma": {"busy_timeout(5000)", "foreign_keys(ON)"},
	}
	if readOnly {
		settings.Set("mode", "ro")
	} else {
		settings.Set("mode", "rw")
		settings.Add("_pragma", "journal_mode(WAL)")
		settings.Add("_pragma", "synchronous(FULL)")
		settings.Set("_txlock", "immediate")
	}
	for _, pragma := range filePragmas {
		settings.Add("_pragma", pragma)
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: settings.Encode()}).String()
}

func reserveDatabaseFile(path string) (bool, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, f.Close()
}

func checkDatabaseHeader(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var header [100]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return fmt.Errorf("read metadata database header %q: %w", path, err)
	}
	if string(header[:16]) != "SQLite format 3\x00" {
		if binary.LittleEndian.Uint32(header[16:20]) == 0xed0cdaed {
			return fmt.Errorf("%q is a legacy Bolt database; stop the server and run sto-migrate-old-db", path)
		}
		return fmt.Errorf("%q is not a SQLite database", path)
	}
	return nil
}
