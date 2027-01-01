package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvPrecedenceAndParsing(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	tursoPath := filepath.Join(dir, ".env.turso")

	if err := os.WriteFile(envPath, []byte(`
# Comment line
STORE_DRIVER=turso
export TURSO_DATABASE_URL="libsql://from-dotenv.turso.io"
TURSO_AUTH_TOKEN='enc:v1:abc=def=='
QUOTED_MULTILINE="line1\nline2"
`), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	if err := os.WriteFile(tursoPath, []byte(`
TURSO_DATABASE_URL=libsql://fallback-should-not-win.turso.io
SECRET_ENCRYPTION_KEY=key-from-turso-file
`), 0o600); err != nil {
		t.Fatalf("write .env.turso: %v", err)
	}

	env := map[string]string{
		"STORE_DRIVER": "sqlite", // pre-existing OS env must win over .env
	}
	lookup := func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
	setenv := func(k, v string) error {
		env[k] = v
		return nil
	}

	ok, err := loadDotEnvFile(envPath, lookup, setenv)
	if err != nil || !ok {
		t.Fatalf("load .env: ok=%v err=%v", ok, err)
	}
	ok, err = loadDotEnvFile(tursoPath, lookup, setenv)
	if err != nil || !ok {
		t.Fatalf("load .env.turso: ok=%v err=%v", ok, err)
	}

	if env["STORE_DRIVER"] != "sqlite" {
		t.Fatalf("existing OS env must not be overwritten, got %q", env["STORE_DRIVER"])
	}
	if env["TURSO_DATABASE_URL"] != "libsql://from-dotenv.turso.io" {
		t.Fatalf(".env must win over .env.turso, got %q", env["TURSO_DATABASE_URL"])
	}
	if env["TURSO_AUTH_TOKEN"] != "enc:v1:abc=def==" {
		t.Fatalf("single-quoted value with '=' not preserved: %q", env["TURSO_AUTH_TOKEN"])
	}
	if env["SECRET_ENCRYPTION_KEY"] != "key-from-turso-file" {
		t.Fatalf("fallback key from .env.turso not loaded: %q", env["SECRET_ENCRYPTION_KEY"])
	}
	if env["QUOTED_MULTILINE"] != "line1\nline2" {
		t.Fatalf("double-quoted escape not decoded: %q", env["QUOTED_MULTILINE"])
	}

	// Missing file is cleanly ignored
	ok, err = loadDotEnvFile(filepath.Join(dir, "missing.env"), lookup, setenv)
	if err != nil || ok {
		t.Fatalf("expected missing file to be ignored, got ok=%v err=%v", ok, err)
	}
}
