// Package store is the persistence layer of kiusan. Handlers talk to
// storage only through the MeetingStore interface, so the backend can be
// swapped without touching request code.
//
// Supported backends (selected via the KIUSAN_STORE environment variable;
// the DSN passed to Open is assembled by the app's config layer from the
// KIUSAN_DB_* parts, see the main package's config.go):
//
//   - "sqlite" (or empty): GORM + pure-Go sqlite (no cgo). This is the
//     default and needs no configuration; the DSN is the data file path
//     (default "./meetings.db").
//   - "mysql" / "mariadb": GORM + go-sql-driver/mysql.
//     DSN, e.g. "user:pass@tcp(localhost:3306)/kiusan"
//   - "postgres": GORM + pgx.
//     DSN, e.g. "postgres://user:pass@localhost:5432/kiusan?sslmode=disable"
package store

import (
	"errors"
	"fmt"
	"time"

	"github.com/subjut/kiusan/database"
)

// Backend names accepted by Open (and in KIUSAN_STORE).
const (
	BackendMySQL    = "mysql"
	BackendMariaDB  = "mariadb"
	BackendPostgres = "postgres"
	BackendSQLite   = "sqlite"
)

// ErrNotFound is returned by MeetingStore.Get/GetAdmin when no meeting is
// stored under the given key.
var ErrNotFound = errors.New("store: key not found")

// ErrConflict is returned by MeetingStore.Update when the stored meeting's
// Generation no longer matches m.Generation (a concurrent write happened).
var ErrConflict = errors.New("store: update conflict: stale generation")

// Tracef, while set, receives one line per storage operation — the
// per-request load/save trace the app wires to its logger in dev mode
// (KIUSAN_DEV). The lines deliberately carry no link keys, so an exposed
// journal can't reach the capability URLs.
var Tracef func(format string, args ...any)

// trace is Tracef's nil-safe call site (no-op while the hook is unset).
func trace(format string, args ...any) {
	if Tracef != nil {
		Tracef(format, args...)
	}
}

// MeetingStore is the storage contract for meetings. A meeting is stored
// under two random keys: its user link key (the primary key) and its admin
// link key.
type MeetingStore interface {
	// Create stores the meeting, assigns both of its random keys and
	// returns the user link key.
	Create(m *database.Meeting) (string, error)
	// Get returns the meeting stored under the user link key, or
	// ErrNotFound if absent.
	Get(key string) (*database.Meeting, error)
	// GetAdmin returns the meeting stored under the admin link key, or
	// ErrNotFound if absent.
	GetAdmin(key string) (*database.Meeting, error)
	// Update writes m back, but only if the stored meeting still has
	// Generation == m.Generation; the stored Generation then advances by
	// one (mirrored onto m). It returns ErrConflict otherwise.
	Update(m *database.Meeting) error
	// Delete removes the meeting stored under key.
	Delete(key string) error
	// PurgeFinished deletes the finished meetings — closed or past
	// their end date — that finished at least months ago (calendar
	// months after the earlier of closure and end date), and returns
	// how many it removed.
	PurgeFinished(now time.Time, months int) (int, error)
	// Close releases the backend's resources.
	Close() error
}

// defaultSqliteName is the default data-file name, used when no DSN is
// set for the default sqlite backend.
const defaultSqliteName = "meetings.db"

// Store combines the meeting and vote storage contracts. A single
// backend serves both, so Open returns this combined interface.
type Store interface {
	MeetingStore
	VoteStore
	// Maintenance performs the backend's periodic housekeeping:
	// sqlite checkpoints its WAL (and compacts the file while compact
	// is set — call it after a purge removed rows); the relational
	// backends maintain themselves and it is a no-op there.
	Maintenance(compact bool) error
}

// Open returns a Store for the given backend kind. An empty kind
// selects the default sqlite backend; mysql, mariadb and postgres need a
// DSN (sqlite falls back to defaultSqliteName).
func Open(kind, dsn string) (Store, error) {
	switch kind {
	case "", BackendSQLite:
		if dsn == "" {
			dsn = defaultSqliteName
		}
		return openGorm(BackendSQLite, dsn)
	case BackendMySQL, BackendMariaDB, BackendPostgres:
		return openGorm(kind, dsn)
	default:
		return nil, fmt.Errorf("store: unknown backend %q (valid: %s, %s, %s, %s)",
			kind, BackendMySQL, BackendMariaDB, BackendPostgres, BackendSQLite)
	}
}
