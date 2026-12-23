package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sync"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
)

// Repo provides typed access to the bombvault SQLite database.
type Repo struct {
	db *sql.DB
	// keyed is db where it was opened with a key.
	keyed *sealeddb.DB
	// settingsMu serialises writes to the settings row. UpdateSettings rewrites
	// every column, so an unserialised read-modify-write reverts whatever another
	// writer changed in between. MutateSettings also holds a transaction, which
	// covers a second Repo on the same database.
	settingsMu sync.Mutex
	// hooksMu guards the run hooks. They are installed during startup,
	// but tests install them after New while other goroutines finish runs.
	hooksMu     sync.RWMutex
	runFinished []func(RunFinished)
	runStarted  func(RunStarted)
}

// New wraps db in a Repo. Migrate must have been called before using the Repo.
func New(db *sql.DB) *Repo {
	return &Repo{db: db}
}

// NewKeyed wraps a database opened with a key in a Repo, as New does.
func NewKeyed(db *sealeddb.DB) *Repo {
	return &Repo{db: db.DB, keyed: db}
}

// newID returns a 16-byte (32 hex char) cryptographically random ID.
func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("newID: %v", err))
	}
	return hex.EncodeToString(b)
}
