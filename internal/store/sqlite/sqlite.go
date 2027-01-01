package sqlite

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"boat-tourism/internal/store"
	"boat-tourism/internal/store/sqlengine"
)

const (
	Driver              = store.DriverSQLite
	DefaultFileName     = "boat-tourism.sqlite"
	DefaultJournalMode  = "WAL"
	DefaultBusyTimeout  = 5 * time.Second
	DefaultMaxOpenConns = 1
)

var validJournalModes = map[string]bool{
	"WAL":      true,
	"DELETE":   true,
	"TRUNCATE": true,
	"PERSIST":  true,
	"MEMORY":   true,
	"OFF":      true,
}

var _ store.Store = (*Store)(nil)

// Props holds configuration properties specific to the local SQLite store implementation.
type Props struct {
	DBPath         string
	DataDir        string
	FileName       string
	SeedConfigPath string
	JournalMode    string
	BusyTimeout    time.Duration
	ForeignKeys    bool
	MaxOpenConns   int
}

// Option configures local SQLite Props using the functional options pattern.
type Option = store.Option[Props]

// DefaultProps returns baseline defaults for a local SQLite database.
func DefaultProps() Props {
	return Props{
		FileName:     DefaultFileName,
		JournalMode:  DefaultJournalMode,
		BusyTimeout:  DefaultBusyTimeout,
		ForeignKeys:  true,
		MaxOpenConns: 1,
	}
}

// WithDBPath sets the exact path to the SQLite database file.
func WithDBPath(path string) Option {
	return func(p *Props) error {
		p.DBPath = strings.TrimSpace(path)
		return nil
	}
}

// WithDataDir sets the directory used when DBPath is not explicitly provided.
func WithDataDir(dir string) Option {
	return func(p *Props) error {
		p.DataDir = strings.TrimSpace(dir)
		return nil
	}
}

// WithFileName overrides the SQLite filename placed inside DataDir (default: boat-tourism.sqlite).
func WithFileName(name string) Option {
	return func(p *Props) error {
		p.FileName = strings.TrimSpace(name)
		return nil
	}
}

// WithSeedConfigPath sets the JSON file used to seed an empty database.
func WithSeedConfigPath(path string) Option {
	return func(p *Props) error {
		p.SeedConfigPath = strings.TrimSpace(path)
		return nil
	}
}

// WithJournalMode configures PRAGMA journal_mode (WAL, DELETE, TRUNCATE, PERSIST, MEMORY, OFF).
func WithJournalMode(mode string) Option {
	return func(p *Props) error {
		if trimmed := strings.TrimSpace(mode); trimmed != "" {
			p.JournalMode = strings.ToUpper(trimmed)
		}
		return nil
	}
}

// WithBusyTimeout configures PRAGMA busy_timeout.
func WithBusyTimeout(d time.Duration) Option {
	return func(p *Props) error {
		p.BusyTimeout = d
		return nil
	}
}

// WithForeignKeys configures PRAGMA foreign_keys.
func WithForeignKeys(enabled bool) Option {
	return func(p *Props) error {
		p.ForeignKeys = enabled
		return nil
	}
}

// WithMaxOpenConns configures the SQLite connection pool limit (default 1 for single-writer SQLite).
func WithMaxOpenConns(n int) Option {
	return func(p *Props) error {
		p.MaxOpenConns = n
		return nil
	}
}

// ResolvedDBPath returns the effective SQLite file path derived from DBPath or DataDir/FileName.
func (p Props) ResolvedDBPath() string {
	if p.DBPath != "" {
		return p.DBPath
	}
	if p.DataDir == "" {
		return ""
	}
	name := p.FileName
	if name == "" {
		name = DefaultFileName
	}
	return filepath.Join(p.DataDir, name)
}

// Validate checks all local SQLite properties without opening files or databases.
func (p *Props) Validate() error {
	errs := store.NewValidationErrors(Driver)

	dbPath := p.ResolvedDBPath()
	if dbPath == "" {
		errs.Add("dbPath", "requires dbPath or dataDir")
	} else {
		lower := strings.ToLower(dbPath)
		for _, scheme := range []string{"libsql://", "http://", "https://", "ws://", "wss://"} {
			if strings.HasPrefix(lower, scheme) {
				errs.Addf("dbPath", "must be a local file path, not remote URL %q (use driver=turso for remote SQLite)", dbPath)
				break
			}
		}
	}

	if p.FileName != "" && (strings.ContainsAny(p.FileName, `/\`) || p.FileName == "." || p.FileName == "..") {
		errs.Add("fileName", "must be a plain filename without path separators")
	}

	mode := strings.ToUpper(strings.TrimSpace(p.JournalMode))
	if mode == "" {
		mode = DefaultJournalMode
	}
	if !validJournalModes[mode] {
		errs.Addf("journalMode", "unsupported mode %q (expected WAL, DELETE, TRUNCATE, PERSIST, MEMORY, or OFF)", p.JournalMode)
	}
	p.JournalMode = mode

	if p.BusyTimeout < 0 {
		errs.Add("busyTimeout", "must be >= 0")
	}
	if p.MaxOpenConns < 1 {
		errs.Add("maxOpenConns", "must be >= 1")
	}

	return errs.Err()
}

// Validate applies functional options and validates local SQLite properties without opening the database.
func Validate(opts ...Option) error {
	_, err := store.ApplyOptions(DefaultProps(), opts...)
	return err
}

// Store is the local SQLite implementation of store.Store.
type Store struct {
	*sqlengine.Engine
	props Props
}

// New validates functional options and opens a local SQLite database.
func New(opts ...Option) (*Store, error) {
	props, err := store.ApplyOptions(DefaultProps(), opts...)
	if err != nil {
		return nil, err
	}

	dbPath := props.ResolvedDBPath()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create sqlite data dir: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open local sqlite: %w", err)
	}
	db.SetMaxOpenConns(props.MaxOpenConns)
	db.SetMaxIdleConns(props.MaxOpenConns)

	fkVal := "OFF"
	if props.ForeignKeys {
		fkVal = "ON"
	}
	pragmas := []string{
		fmt.Sprintf("PRAGMA journal_mode = %s;", props.JournalMode),
		fmt.Sprintf("PRAGMA busy_timeout = %d;", props.BusyTimeout.Milliseconds()),
		fmt.Sprintf("PRAGMA foreign_keys = %s;", fkVal),
	}
	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply %s: %w", pragma, err)
		}
	}

	info := store.Info{
		Driver:      Driver,
		DisplayName: "Local SQLite",
		Remote:      false,
		Target:      dbPath,
		AuthSummary: "local file",
	}
	engine, err := sqlengine.New(db, info, props.SeedConfigPath)
	if err != nil {
		return nil, err
	}
	return &Store{Engine: engine, props: props}, nil
}

// Props returns a copy of the validated properties used to initialize this store.
func (s *Store) Props() Props {
	return s.props
}
