package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"boat-tourism/internal/secretbox"
)

func envFromMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaultsWithoutConfigFile(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadWithEnv(dir, envFromMap(nil))
	if err != nil {
		t.Fatalf("LoadWithEnv: %v", err)
	}
	if !cfg.Cache.Enabled || cfg.Cache.TTL != 10*time.Minute || cfg.Cache.MaxEntries != DefaultCacheMaxEntries {
		t.Fatalf("unexpected cache defaults: %+v", cfg.Cache)
	}
	if cfg.Server.Host != "127.0.0.1" || cfg.Server.Port != "4173" {
		t.Fatalf("unexpected server defaults: %+v", cfg.Server)
	}
	if cfg.Storage.DataDir != filepath.Join(dir, "data") {
		t.Fatalf("unexpected dataDir: %s", cfg.Storage.DataDir)
	}
	if !cfg.Fallback.Enabled || cfg.Fallback.File != filepath.Join(dir, DefaultFallbackFile) {
		t.Fatalf("unexpected fallback defaults: %+v", cfg.Fallback)
	}
	if cfg.Email.Enabled || cfg.Email.Provider != EmailProviderBrevo || !cfg.Email.NotifyCustomer || cfg.Email.Timeout != 15*time.Second {
		t.Fatalf("unexpected email defaults: %+v", cfg.Email)
	}
	if cfg.WhatsApp.Enabled || cfg.WhatsApp.Provider != WhatsAppProviderMeta || !cfg.WhatsApp.NotifyCustomer ||
		cfg.WhatsApp.Timeout != 15*time.Second || cfg.WhatsApp.MetaAPIVersion != "v21.0" || cfg.WhatsApp.TemplateLanguage != "en" {
		t.Fatalf("unexpected whatsapp defaults: %+v", cfg.WhatsApp)
	}
}

func TestLoadServiceConfigFileAndEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	content := `{
		"server": { "host": "0.0.0.0", "port": "9090" },
		"storage": { "dataDir": "custom-data" },
		"cache": { "enabled": false, "ttl": "5m", "maxEntries": 128 },
		"fallback": { "enabled": false, "file": "custom-default.json" },
		"email": {
			"enabled": true,
			"provider": "resend",
			"apiKey": "must-be-ignored-from-json",
			"gmailRefreshToken": "must-be-ignored-from-json",
			"from": "bookings@example.com",
			"to": "owner@gmail.com",
			"notifyCustomer": false,
			"timeout": "20s"
		},
		"whatsapp": {
			"enabled": true,
			"provider": "twilio",
			"metaAccessToken": "must-be-ignored-from-json",
			"twilioAuthToken": "must-be-ignored-from-json",
			"to": "+919876543210",
			"notifyCustomer": false,
			"timeout": "25s",
			"metaApiVersion": "v22.0",
			"templateLanguage": "en_US",
			"customerTemplate": "booking_update"
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, DefaultServiceConfigFile), []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadWithEnv(dir, envFromMap(nil))
	if err != nil {
		t.Fatalf("LoadWithEnv from file: %v", err)
	}
	if cfg.Cache.Enabled || cfg.Cache.TTL != 5*time.Minute || cfg.Cache.MaxEntries != 128 {
		t.Fatalf("file cache settings not applied: %+v", cfg.Cache)
	}
	if cfg.Server.Host != "0.0.0.0" || cfg.Server.Port != "9090" || cfg.Storage.DataDir != filepath.Join(dir, "custom-data") {
		t.Fatalf("file server/storage settings not applied: %+v", cfg)
	}
	if cfg.Fallback.Enabled || cfg.Fallback.File != filepath.Join(dir, "custom-default.json") {
		t.Fatalf("file fallback settings not applied: %+v", cfg.Fallback)
	}
	if !cfg.Email.Enabled || cfg.Email.Provider != EmailProviderResend ||
		cfg.Email.From != "bookings@example.com" || cfg.Email.To != "owner@gmail.com" ||
		cfg.Email.NotifyCustomer || cfg.Email.Timeout != 20*time.Second {
		t.Fatalf("file email settings not applied: %+v", cfg.Email)
	}
	if cfg.Email.APIKey != "" || cfg.Email.GmailRefreshToken != "" {
		t.Fatalf("email secrets must never be loaded from service-config.json, got %+v", cfg.Email)
	}
	if !cfg.WhatsApp.Enabled || cfg.WhatsApp.Provider != WhatsAppProviderTwilio ||
		cfg.WhatsApp.To != "+919876543210" || cfg.WhatsApp.NotifyCustomer ||
		cfg.WhatsApp.Timeout != 25*time.Second || cfg.WhatsApp.MetaAPIVersion != "v22.0" ||
		cfg.WhatsApp.TemplateLanguage != "en_US" || cfg.WhatsApp.CustomerTemplate != "booking_update" {
		t.Fatalf("file whatsapp settings not applied: %+v", cfg.WhatsApp)
	}
	if cfg.WhatsApp.MetaAccessToken != "" || cfg.WhatsApp.TwilioAuthToken != "" {
		t.Fatalf("whatsapp secrets must never be loaded from service-config.json, got %+v", cfg.WhatsApp)
	}

	// Environment variables override file settings cleanly
	cfg, err = LoadWithEnv(dir, envFromMap(map[string]string{
		"CACHE_ENABLED":                 "true",
		"CACHE_TTL":                     "10m",
		"CACHE_MAX_ENTRIES":             "256",
		"FALLBACK_ENABLED":              "true",
		"FALLBACK_FILE":                 "alt-fallback.json",
		"EMAIL_ENABLED":                 "true",
		"EMAIL_PROVIDER":                "gmail-api",
		"EMAIL_FROM":                    "river@gmail.com",
		"EMAIL_TO":                      "owner1@gmail.com,owner2@gmail.com",
		"EMAIL_NOTIFY_CUSTOMER":         "true",
		"EMAIL_TIMEOUT":                 "12s",
		"EMAIL_API_KEY":                 "re_test_key",
		"GMAIL_CLIENT_ID":               "client-id",
		"GMAIL_CLIENT_SECRET":           "client-secret",
		"GMAIL_REFRESH_TOKEN":           "refresh-token",
		"WHATSAPP_ENABLED":              "true",
		"WHATSAPP_PROVIDER":             "meta-cloud",
		"WHATSAPP_TO":                   "+919900112233,+919900112244",
		"WHATSAPP_NOTIFY_CUSTOMER":      "true",
		"WHATSAPP_TIMEOUT":              "10s",
		"WHATSAPP_META_API_VERSION":     "v21.0",
		"WHATSAPP_META_ACCESS_TOKEN":    "EAAG-secret",
		"WHATSAPP_META_PHONE_NUMBER_ID": "1234567890",
		"WHATSAPP_TWILIO_ACCOUNT_SID":   "AC123",
		"WHATSAPP_TWILIO_AUTH_TOKEN":    "tw-secret",
		"WHATSAPP_TWILIO_FROM":          "+14155238886",
		"PORT":                          "8081",
		"DATA_DIR":                      "/tmp/boat-data",
	}))
	if err != nil {
		t.Fatalf("LoadWithEnv with overrides: %v", err)
	}
	if !cfg.Cache.Enabled || cfg.Cache.TTL != 10*time.Minute || cfg.Cache.MaxEntries != 256 {
		t.Fatalf("env cache overrides not applied: %+v", cfg.Cache)
	}
	if !cfg.Fallback.Enabled || cfg.Fallback.File != filepath.Join(dir, "alt-fallback.json") {
		t.Fatalf("env fallback overrides not applied: %+v", cfg.Fallback)
	}
	if !cfg.Email.Enabled || cfg.Email.Provider != EmailProviderGmailAPI ||
		cfg.Email.APIKey != "re_test_key" || cfg.Email.GmailClientID != "client-id" ||
		cfg.Email.GmailClientSecret != "client-secret" || cfg.Email.GmailRefreshToken != "refresh-token" ||
		cfg.Email.To != "owner1@gmail.com,owner2@gmail.com" || !cfg.Email.NotifyCustomer || cfg.Email.Timeout != 12*time.Second {
		t.Fatalf("env email overrides not applied: %+v", cfg.Email)
	}
	if !cfg.WhatsApp.Enabled || cfg.WhatsApp.Provider != WhatsAppProviderMeta ||
		cfg.WhatsApp.To != "+919900112233,+919900112244" || !cfg.WhatsApp.NotifyCustomer ||
		cfg.WhatsApp.Timeout != 10*time.Second || cfg.WhatsApp.MetaAccessToken != "EAAG-secret" ||
		cfg.WhatsApp.MetaPhoneNumberID != "1234567890" || cfg.WhatsApp.TwilioAccountSID != "AC123" ||
		cfg.WhatsApp.TwilioAuthToken != "tw-secret" || cfg.WhatsApp.TwilioFrom != "+14155238886" {
		t.Fatalf("env whatsapp overrides not applied: %+v", cfg.WhatsApp)
	}
	if cfg.Server.Port != "8081" || cfg.Storage.DataDir != "/tmp/boat-data" {
		t.Fatalf("env server/storage overrides not applied: %+v", cfg)
	}
}

func TestLoadRejectsInvalidConfig(t *testing.T) {
	dir := t.TempDir()

	// Explicit missing SERVICE_CONFIG must fail fast
	if _, err := LoadWithEnv(dir, envFromMap(map[string]string{"SERVICE_CONFIG": "does-not-exist.json"})); err == nil {
		t.Fatalf("expected error for missing explicit SERVICE_CONFIG")
	}

	// Invalid CACHE_ENABLED / CACHE_TTL / FALLBACK_ENABLED / EMAIL_*
	for _, env := range []map[string]string{
		{"CACHE_ENABLED": "maybe"},
		{"FALLBACK_ENABLED": "nope"},
		{"CACHE_TTL": "0s"},
		{"CACHE_TTL": "not-a-duration"},
		{"EMAIL_ENABLED": "not-a-bool"},
		{"EMAIL_PROVIDER": "unknown-provider"},
		{"EMAIL_NOTIFY_CUSTOMER": "sometimes"},
		{"EMAIL_TIMEOUT": "-5s"},
		{"WHATSAPP_ENABLED": "sure"},
		{"WHATSAPP_PROVIDER": "signal"},
		{"WHATSAPP_NOTIFY_CUSTOMER": "maybe"},
		{"WHATSAPP_TIMEOUT": "0s"},
	} {
		if _, err := LoadWithEnv(dir, envFromMap(env)); err == nil {
			t.Fatalf("expected error for invalid env %v", env)
		}
	}
}

func TestRepoServiceConfigFileIsValid(t *testing.T) {
	rootDir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs root: %v", err)
	}
	cfg, err := LoadWithEnv(rootDir, envFromMap(nil))
	if err != nil {
		t.Fatalf("load repo service-config.json: %v", err)
	}
	if !cfg.Cache.Enabled || cfg.Cache.TTL != 10*time.Minute {
		t.Fatalf("expected repo service-config.json to enable 10m cache, got %+v", cfg.Cache)
	}
	if !cfg.Fallback.Enabled || cfg.Fallback.File != filepath.Join(rootDir, "site-config.json") {
		t.Fatalf("expected repo service-config.json to enable site-config.json fallback, got %+v", cfg.Fallback)
	}
	if cfg.Email.Enabled || cfg.Email.Provider != EmailProviderBrevo || !cfg.Email.NotifyCustomer {
		t.Fatalf("unexpected repo email config: %+v", cfg.Email)
	}
	if cfg.WhatsApp.Enabled || cfg.WhatsApp.Provider != WhatsAppProviderMeta || !cfg.WhatsApp.NotifyCustomer {
		t.Fatalf("unexpected repo whatsapp config: %+v", cfg.WhatsApp)
	}
}

func TestLoadServiceConfigNestedNotificationsSection(t *testing.T) {
	dir := t.TempDir()
	content := `{
		"notifications": {
			"email": {
				"enabled": true,
				"provider": "brevo",
				"from": "sender@gmail.com",
				"to": "owner@gmail.com",
				"notifyCustomer": false,
				"timeout": "18s"
			},
			"whatsapp": {
				"enabled": true,
				"provider": "twilio",
				"to": "+919900011223",
				"notifyCustomer": false,
				"timeout": "22s"
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, DefaultServiceConfigFile), []byte(content), 0o600); err != nil {
		t.Fatalf("write nested config: %v", err)
	}
	cfg, err := LoadWithEnv(dir, envFromMap(nil))
	if err != nil {
		t.Fatalf("LoadWithEnv nested: %v", err)
	}
	if !cfg.Email.Enabled || cfg.Email.Provider != EmailProviderBrevo || cfg.Email.From != "sender@gmail.com" || cfg.Email.To != "owner@gmail.com" || cfg.Email.NotifyCustomer || cfg.Email.Timeout != 18*time.Second {
		t.Fatalf("nested email config not loaded: %+v", cfg.Email)
	}
	if !cfg.WhatsApp.Enabled || cfg.WhatsApp.Provider != WhatsAppProviderTwilio || cfg.WhatsApp.To != "+919900011223" || cfg.WhatsApp.NotifyCustomer || cfg.WhatsApp.Timeout != 22*time.Second {
		t.Fatalf("nested whatsapp config not loaded: %+v", cfg.WhatsApp)
	}
}

func TestLoadRemoteTursoStorageEncryptedFromEnvAndFile(t *testing.T) {
	dir := t.TempDir()
	key, err := secretbox.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	rawToken := "eyJhbGciOiJFZERTQSIsInR5cCI6IkpXVCJ9.test-turso-payload.test-sig"
	encToken, err := secretbox.Encrypt(rawToken, key)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	// 1. Env-only remote Turso config auto-enables turso driver and decrypts token
	cfg, err := LoadWithEnv(dir, envFromMap(map[string]string{
		"TURSO_DATABASE_URL":    "libsql://example-org.aws-ap-south-1.turso.io",
		"TURSO_AUTH_TOKEN":      encToken,
		"SECRET_ENCRYPTION_KEY": key,
	}))
	if err != nil {
		t.Fatalf("LoadWithEnv remote env: %v", err)
	}
	if !cfg.Storage.IsRemote() || cfg.Storage.Driver != StorageDriverTurso {
		t.Fatalf("expected turso driver, got %+v", cfg.Storage)
	}
	if cfg.Storage.DatabaseURL != "libsql://example-org.aws-ap-south-1.turso.io" {
		t.Fatalf("unexpected DatabaseURL: %q", cfg.Storage.DatabaseURL)
	}
	if cfg.Storage.AuthToken != rawToken || cfg.Storage.AuthTokenSource != "TURSO_AUTH_TOKEN" {
		t.Fatalf("expected decrypted token from TURSO_AUTH_TOKEN, got source=%q", cfg.Storage.AuthTokenSource)
	}

	// 2. service-config.json with encrypted token + SECRET_ENCRYPTION_KEY from env
	fileContent := `{
		"storage": {
			"driver": "turso",
			"databaseUrl": "libsql://from-file.aws-ap-south-1.turso.io",
			"authTokenEncrypted": "` + encToken + `"
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, DefaultServiceConfigFile), []byte(fileContent), 0o600); err != nil {
		t.Fatalf("write service-config.json: %v", err)
	}
	cfg, err = LoadWithEnv(dir, envFromMap(map[string]string{
		"SECRET_ENCRYPTION_KEY": key,
	}))
	if err != nil {
		t.Fatalf("LoadWithEnv remote file: %v", err)
	}
	if !cfg.Storage.IsRemote() || cfg.Storage.DatabaseURL != "libsql://from-file.aws-ap-south-1.turso.io" ||
		cfg.Storage.AuthToken != rawToken || cfg.Storage.AuthTokenSource != "service-config.json" {
		t.Fatalf("unexpected remote file storage config: %+v", cfg.Storage)
	}

	// 3. Explicit DB_DRIVER=local overrides file databaseUrl back to local SQLite
	cfg, err = LoadWithEnv(dir, envFromMap(map[string]string{
		"DB_DRIVER": "local",
	}))
	if err != nil {
		t.Fatalf("LoadWithEnv DB_DRIVER=local override: %v", err)
	}
	if cfg.Storage.IsRemote() || cfg.Storage.Driver != StorageDriverLocal {
		t.Fatalf("expected local driver override, got %+v", cfg.Storage)
	}
}

func TestLoadRemoteTursoRejectsPlaintextTokensAndInvalidConfigs(t *testing.T) {
	dir := t.TempDir()
	key, err := secretbox.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	otherKey, err := secretbox.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey other: %v", err)
	}
	encToken, err := secretbox.Encrypt("real-secret-token", key)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	badEnvs := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "plaintext TURSO_AUTH_TOKEN",
			env: map[string]string{
				"TURSO_DATABASE_URL":    "libsql://example.turso.io",
				"TURSO_AUTH_TOKEN":      "eyJhbGciOiJFZERTQSJ9.plaintext.sig",
				"SECRET_ENCRYPTION_KEY": key,
			},
			want: "must be encrypted",
		},
		{
			name: "plaintext token embedded in URL query",
			env: map[string]string{
				"TURSO_DATABASE_URL":    "libsql://example.turso.io?authToken=eyJplaintext",
				"TURSO_AUTH_TOKEN":      encToken,
				"SECRET_ENCRYPTION_KEY": key,
			},
			want: "not allowed",
		},
		{
			name: "credentials embedded in URL userinfo",
			env: map[string]string{
				"TURSO_DATABASE_URL":    "https://user:pass@example.turso.io",
				"TURSO_AUTH_TOKEN":      encToken,
				"SECRET_ENCRYPTION_KEY": key,
			},
			want: "embedded credentials",
		},
		{
			name: "missing encryption key",
			env: map[string]string{
				"TURSO_DATABASE_URL": "libsql://example.turso.io",
				"TURSO_AUTH_TOKEN":   encToken,
			},
			want: "SECRET_ENCRYPTION_KEY",
		},
		{
			name: "wrong encryption key",
			env: map[string]string{
				"TURSO_DATABASE_URL":    "libsql://example.turso.io",
				"TURSO_AUTH_TOKEN":      encToken,
				"SECRET_ENCRYPTION_KEY": otherKey,
			},
			want: "decrypt",
		},
		{
			name: "remote libsql URL missing auth token",
			env: map[string]string{
				"TURSO_DATABASE_URL": "libsql://example.turso.io",
			},
			want: "requires an encrypted auth token",
		},
		{
			name: "turso driver without URL",
			env: map[string]string{
				"DB_DRIVER": "turso",
			},
			want: "requires storage.databaseUrl",
		},
		{
			name: "invalid DB_DRIVER",
			env: map[string]string{
				"DB_DRIVER": "postgres",
			},
			want: "invalid DB_DRIVER",
		},
	}

	for _, tc := range badEnvs {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadWithEnv(dir, envFromMap(tc.env))
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %q", tc.want, err.Error())
			}
		})
	}

	// Plaintext token in service-config.json must be rejected
	for _, field := range []string{"authToken", "authTokenEncrypted"} {
		cfgDir := t.TempDir()
		content := `{"storage":{"driver":"turso","databaseUrl":"libsql://example.turso.io","` + field + `":"eyJplain"}}`
		if err := os.WriteFile(filepath.Join(cfgDir, DefaultServiceConfigFile), []byte(content), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		if _, err := LoadWithEnv(cfgDir, envFromMap(map[string]string{"SECRET_ENCRYPTION_KEY": key})); err == nil || !strings.Contains(err.Error(), "must be encrypted") {
			t.Fatalf("expected plaintext rejection for %s, got %v", field, err)
		}
	}

	// Loopback http://127.0.0.1 is allowed without token for local sqld dev/tests
	cfg, err := LoadWithEnv(dir, envFromMap(map[string]string{
		"TURSO_DATABASE_URL": "http://127.0.0.1:8080",
	}))
	if err != nil {
		t.Fatalf("expected loopback sqld without token to load, got %v", err)
	}
	if !cfg.Storage.IsRemote() || cfg.Storage.AuthToken != "" {
		t.Fatalf("unexpected loopback config: %+v", cfg.Storage)
	}
}
