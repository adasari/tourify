package factory

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"boat-tourism/internal/secretbox"
	"boat-tourism/internal/store"
	"boat-tourism/internal/store/firestore"
	"boat-tourism/internal/store/sqlite"
	"boat-tourism/internal/store/turso"
)

func TestFactoryValidatesOnlyActiveDriver(t *testing.T) {
	dir := t.TempDir()

	// Active driver = sqlite with valid dataDir, while inactive turso/firestore options are invalid -> must PASS
	if err := Validate(
		WithDriver("local"),
		WithSQLiteOptions(sqlite.WithDataDir(dir)),
		WithTursoOptions(turso.WithDatabaseURL("not-a-valid-url")),
		WithFirestoreOptions(firestore.WithProjectID("INVALID PROJECT")),
	); err != nil {
		t.Fatalf("expected active sqlite validation to ignore inactive driver props, got: %v", err)
	}

	// Active driver = turso with missing URL -> fails turso validation
	if err := Validate(
		WithDriver("turso-db"),
		WithSQLiteOptions(sqlite.WithDataDir(dir)),
	); err == nil || !strings.Contains(err.Error(), "databaseUrl") {
		t.Fatalf("expected turso databaseUrl validation error, got: %v", err)
	}

	// Active driver = firestore (firehose alias) with valid loopback emulator props -> passes
	if err := Validate(
		WithDriver("google-firehose"),
		WithFirestoreOptions(
			firestore.WithProjectID("demo-tourify"),
			firestore.WithEndpoint("http://127.0.0.1:8080"),
		),
	); err != nil {
		t.Fatalf("expected firestore emulator validation to pass, got: %v", err)
	}

	// Active driver = firestore with remote endpoint but no encrypted credentials -> fails
	if err := Validate(
		WithDriver(store.DriverFirestore),
		WithFirestoreOptions(
			firestore.WithProjectID("tourify-prod-123"),
			firestore.WithEndpoint("https://firestore.googleapis.com"),
		),
	); err == nil || !strings.Contains(err.Error(), "credentials") {
		t.Fatalf("expected firestore credentials validation error, got: %v", err)
	}

	// Valid encrypted turso credentials pass Validate without opening network connection
	key, err := secretbox.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	encToken, err := secretbox.Encrypt("turso-secret-jwt", key)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if err := Validate(
		WithDriver("turso"),
		WithTursoOptions(
			turso.WithDatabaseURL("libsql://demo-org.aws-ap-south-1.turso.io"),
			turso.WithEncryptedAuthToken(encToken, "TURSO_AUTH_TOKEN"),
			turso.WithEncryptionKey(key),
		),
	); err != nil {
		t.Fatalf("expected valid encrypted turso config to pass Validate, got: %v", err)
	}

	// Default (omitted) driver resolves to turso and validates turso props
	if err := Validate(
		WithSQLiteOptions(sqlite.WithDataDir(dir)),
	); err == nil || !strings.Contains(err.Error(), "databaseUrl") {
		t.Fatalf("expected default turso databaseUrl validation error, got: %v", err)
	}

	// Unsupported driver fails fast
	if err := Validate(WithDriver("dynamodb")); err == nil || !errors.Is(err, store.ErrUnknownDriver) {
		t.Fatalf("expected ErrUnknownDriver, got: %v", err)
	}
}

func TestFactoryOpensLocalSQLiteStore(t *testing.T) {
	dir := t.TempDir()
	seedPath := filepath.Join("..", "..", "..", "site-config.json")

	st, err := Open(
		WithDriver("sqlite"),
		WithSeedConfigPath(seedPath),
		WithSQLiteOptions(sqlite.WithDataDir(dir)),
	)
	if err != nil {
		t.Fatalf("factory.Open sqlite: %v", err)
	}
	defer st.Close()

	info := st.Info()
	if info.Driver != store.DriverSQLite || info.Remote {
		t.Fatalf("unexpected store info: %+v", info)
	}
	cfg, err := st.GetPublicSiteConfig()
	if err != nil || cfg.Business.Name == "" || len(cfg.Packages) == 0 {
		t.Fatalf("expected seeded public config from factory sqlite store, got %+v err=%v", cfg, err)
	}
}
