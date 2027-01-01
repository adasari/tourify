package factory

import (
	"fmt"
	"strings"

	"boat-tourism/internal/store"
	"boat-tourism/internal/store/firestore"
	"boat-tourism/internal/store/sqlite"
	"boat-tourism/internal/store/turso"
)

// Config holds the driver selection and per-implementation functional options
// used to validate or open the single active data store.
type Config struct {
	Driver         string
	SeedConfigPath string

	SQLiteOptions    []sqlite.Option
	TursoOptions     []turso.Option
	FirestoreOptions []firestore.Option
}

// Option configures a factory Config via the functional options pattern.
type Option = store.Option[Config]

// WithDriver selects which data store backend to validate/open
// ("sqlite", "turso", or "firestore"; common aliases are accepted).
func WithDriver(driver string) Option {
	return func(c *Config) error {
		c.Driver = strings.TrimSpace(driver)
		return nil
	}
}

// WithSeedConfigPath configures the seed JSON file path forwarded to the
// selected data store backend (appended before backend-specific overrides if
// set via backend options, or applied as the default seed path).
func WithSeedConfigPath(path string) Option {
	return func(c *Config) error {
		c.SeedConfigPath = strings.TrimSpace(path)
		return nil
	}
}

// WithSQLiteOptions appends functional options for the local SQLite store.
func WithSQLiteOptions(opts ...sqlite.Option) Option {
	return func(c *Config) error {
		c.SQLiteOptions = append(c.SQLiteOptions, opts...)
		return nil
	}
}

// WithTursoOptions appends functional options for the remote Turso/libSQL store.
func WithTursoOptions(opts ...turso.Option) Option {
	return func(c *Config) error {
		c.TursoOptions = append(c.TursoOptions, opts...)
		return nil
	}
}

// WithFirestoreOptions appends functional options for the Google Cloud Firestore store.
func WithFirestoreOptions(opts ...firestore.Option) Option {
	return func(c *Config) error {
		c.FirestoreOptions = append(c.FirestoreOptions, opts...)
		return nil
	}
}

// Validate parses and validates the selected store driver and delegates
// property validation to that implementation's own validator.
func (c *Config) Validate() error {
	driver, err := store.NormalizeDriver(c.Driver)
	if err != nil {
		return err
	}
	c.Driver = driver

	switch driver {
	case store.DriverSQLite:
		return sqlite.Validate(c.effectiveSQLiteOptions()...)
	case store.DriverTurso:
		return turso.Validate(c.effectiveTursoOptions()...)
	case store.DriverFirestore:
		return firestore.Validate(c.effectiveFirestoreOptions()...)
	default:
		return fmt.Errorf("%w %q", store.ErrUnknownDriver, driver)
	}
}

func (c *Config) effectiveSQLiteOptions() []sqlite.Option {
	if c.SeedConfigPath == "" {
		return c.SQLiteOptions
	}
	out := make([]sqlite.Option, 0, len(c.SQLiteOptions)+1)
	out = append(out, sqlite.WithSeedConfigPath(c.SeedConfigPath))
	out = append(out, c.SQLiteOptions...)
	return out
}

func (c *Config) effectiveTursoOptions() []turso.Option {
	if c.SeedConfigPath == "" {
		return c.TursoOptions
	}
	out := make([]turso.Option, 0, len(c.TursoOptions)+1)
	out = append(out, turso.WithSeedConfigPath(c.SeedConfigPath))
	out = append(out, c.TursoOptions...)
	return out
}

func (c *Config) effectiveFirestoreOptions() []firestore.Option {
	if c.SeedConfigPath == "" {
		return c.FirestoreOptions
	}
	out := make([]firestore.Option, 0, len(c.FirestoreOptions)+1)
	out = append(out, firestore.WithSeedConfigPath(c.SeedConfigPath))
	out = append(out, c.FirestoreOptions...)
	return out
}

// Validate applies functional options and validates only the selected data store
// implementation without opening network connections or files.
func Validate(opts ...Option) error {
	_, err := store.ApplyOptions(Config{}, opts...)
	return err
}

// Open applies functional options, validates the selected store implementation,
// and opens the active store.Store.
func Open(opts ...Option) (store.Store, error) {
	cfg, err := store.ApplyOptions(Config{}, opts...)
	if err != nil {
		return nil, err
	}

	switch cfg.Driver {
	case store.DriverSQLite:
		return sqlite.New(cfg.effectiveSQLiteOptions()...)
	case store.DriverTurso:
		return turso.New(cfg.effectiveTursoOptions()...)
	case store.DriverFirestore:
		return firestore.New(cfg.effectiveFirestoreOptions()...)
	default:
		return nil, fmt.Errorf("%w %q", store.ErrUnknownDriver, cfg.Driver)
	}
}
