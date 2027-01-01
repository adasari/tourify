package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"boat-tourism/internal/secretbox"
	"boat-tourism/internal/store"
	"boat-tourism/internal/store/factory"
	"boat-tourism/internal/store/firestore"
	"boat-tourism/internal/store/sqlite"
	"boat-tourism/internal/store/turso"
)

const (
	DefaultServiceConfigFile        = "service-config.json"
	DefaultPort                     = "4173"
	DefaultDataDir                  = "data"
	DefaultStorageDriver            = store.DefaultDriver
	DefaultCacheEnabled             = true
	DefaultCacheTTL                 = 10 * time.Minute
	DefaultCacheMaxEntries          = 512
	DefaultFallbackEnabled          = true
	DefaultFallbackFile             = "site-config.json"
	DefaultEmailEnabled             = false
	DefaultEmailProvider            = "brevo"
	DefaultEmailNotifyCustomer      = true
	DefaultEmailTimeout             = 15 * time.Second
	DefaultWhatsAppEnabled          = false
	DefaultWhatsAppProvider         = "meta"
	DefaultWhatsAppNotifyCustomer   = true
	DefaultWhatsAppTimeout          = 15 * time.Second
	DefaultWhatsAppMetaAPIVersion   = "v21.0"
	DefaultWhatsAppTemplateLanguage = "en"
)

const (
	StorageDriverSQLite    = store.DriverSQLite
	StorageDriverLocal     = store.DriverSQLite
	StorageDriverTurso     = store.DriverTurso
	StorageDriverFirestore = store.DriverFirestore

	EmailProviderResend   = "resend"
	EmailProviderBrevo    = "brevo"
	EmailProviderGmailAPI = "gmail_api"

	WhatsAppProviderMeta   = "meta"
	WhatsAppProviderTwilio = "twilio"
)

type ServerConfig struct {
	Host string
	Port string
}

type SQLiteStorageConfig struct {
	DataDir      string
	FileName     string
	JournalMode  string
	BusyTimeout  time.Duration
	ForeignKeys  bool
	MaxOpenConns int
}

type TursoStorageConfig struct {
	DatabaseURL        string
	EncryptedAuthToken string
	AuthTokenSource    string
	PingTimeout        time.Duration
	MaxOpenConns       int
	MaxIdleConns       int
	ConnMaxIdleTime    time.Duration
}

type FirestoreStorageConfig struct {
	ProjectID            string
	DatabaseID           string
	CollectionPrefix     string
	Endpoint             string
	EncryptedCredentials string
	CredentialsSource    string
	Timeout              time.Duration
}

type StorageConfig struct {
	Driver        string
	DataDir       string
	EncryptionKey string

	SQLite    SQLiteStorageConfig
	Turso     TursoStorageConfig
	Firestore FirestoreStorageConfig
}

func (s StorageConfig) IsRemote() bool {
	return s.Driver == StorageDriverTurso || s.Driver == StorageDriverFirestore
}

// FactoryOptions builds the functional options passed to internal/store/factory
// for both validation and store instantiation.
func (s StorageConfig) FactoryOptions(seedConfigPath string) []factory.Option {
	sqliteDataDir := s.SQLite.DataDir
	if sqliteDataDir == "" {
		sqliteDataDir = s.DataDir
	}
	sqliteOpts := []sqlite.Option{
		sqlite.WithDataDir(sqliteDataDir),
		sqlite.WithFileName(s.SQLite.FileName),
		sqlite.WithJournalMode(s.SQLite.JournalMode),
		sqlite.WithBusyTimeout(s.SQLite.BusyTimeout),
		sqlite.WithForeignKeys(s.SQLite.ForeignKeys),
		sqlite.WithMaxOpenConns(s.SQLite.MaxOpenConns),
	}

	tursoOpts := []turso.Option{
		turso.WithDatabaseURL(s.Turso.DatabaseURL),
		turso.WithEncryptedAuthToken(s.Turso.EncryptedAuthToken, s.Turso.AuthTokenSource),
		turso.WithEncryptionKey(s.EncryptionKey),
		turso.WithPingTimeout(s.Turso.PingTimeout),
		turso.WithPool(s.Turso.MaxOpenConns, s.Turso.MaxIdleConns, s.Turso.ConnMaxIdleTime),
	}

	firestoreOpts := []firestore.Option{
		firestore.WithProjectID(s.Firestore.ProjectID),
		firestore.WithDatabaseID(s.Firestore.DatabaseID),
		firestore.WithCollectionPrefix(s.Firestore.CollectionPrefix),
		firestore.WithEndpoint(s.Firestore.Endpoint),
		firestore.WithEncryptedCredentials(s.Firestore.EncryptedCredentials, s.Firestore.CredentialsSource),
		firestore.WithEncryptionKey(s.EncryptionKey),
		firestore.WithTimeout(s.Firestore.Timeout),
	}

	opts := []factory.Option{
		factory.WithDriver(s.Driver),
		factory.WithSQLiteOptions(sqliteOpts...),
		factory.WithTursoOptions(tursoOpts...),
		factory.WithFirestoreOptions(firestoreOpts...),
	}
	if strings.TrimSpace(seedConfigPath) != "" {
		opts = append(opts, factory.WithSeedConfigPath(seedConfigPath))
	}
	return opts
}

type CacheConfig struct {
	Enabled    bool
	TTL        time.Duration
	MaxEntries int
}

type FallbackConfig struct {
	Enabled bool
	File    string
}

type EmailConfig struct {
	Enabled           bool
	Provider          string
	From              string
	To                string
	NotifyCustomer    bool
	Timeout           time.Duration
	APIKey            string
	GmailClientID     string
	GmailClientSecret string
	GmailRefreshToken string
}

type WhatsAppConfig struct {
	Enabled           bool
	Provider          string
	To                string
	NotifyCustomer    bool
	Timeout           time.Duration
	MetaAPIVersion    string
	TemplateLanguage  string
	CustomerTemplate  string
	MetaAccessToken   string
	MetaPhoneNumberID string
	TwilioAccountSID  string
	TwilioAuthToken   string
	TwilioFrom        string
}

type ServiceConfig struct {
	Server        ServerConfig
	Storage       StorageConfig
	Cache         CacheConfig
	Fallback      FallbackConfig
	Email         EmailConfig
	WhatsApp      WhatsAppConfig
	IsProduction  bool
	AdminUsername string
	AdminPassword string
	ConfigPath    string
}

type fileServiceConfig struct {
	Server        *fileServerConfig        `json:"server"`
	Storage       *fileStorageConfig       `json:"storage"`
	Cache         *fileCacheConfig         `json:"cache"`
	Fallback      *fileFallbackConfig      `json:"fallback"`
	Notifications *fileNotificationsConfig `json:"notifications"`
	// Legacy top-level keys remain accepted for backwards compatibility.
	Email    *fileEmailConfig    `json:"email"`
	WhatsApp *fileWhatsAppConfig `json:"whatsapp"`
}

type fileNotificationsConfig struct {
	Email    *fileEmailConfig    `json:"email"`
	WhatsApp *fileWhatsAppConfig `json:"whatsapp"`
}

type fileServerConfig struct {
	Host string `json:"host"`
	Port string `json:"port"`
}

type fileStorageConfig struct {
	Driver  string `json:"driver"`
	DataDir string `json:"dataDir"`

	SQLite    *fileSQLiteStorageConfig    `json:"sqlite"`
	Turso     *fileTursoStorageConfig     `json:"turso"`
	Firestore *fileFirestoreStorageConfig `json:"firestore"`

	// Legacy flat Turso fields remain accepted for backwards compatibility.
	DatabaseURL        string `json:"databaseUrl"`
	AuthTokenEncrypted string `json:"authTokenEncrypted"`
	AuthToken          string `json:"authToken"`
}

type fileSQLiteStorageConfig struct {
	DataDir      string `json:"dataDir"`
	FileName     string `json:"fileName"`
	JournalMode  string `json:"journalMode"`
	BusyTimeout  string `json:"busyTimeout"`
	ForeignKeys  *bool  `json:"foreignKeys"`
	MaxOpenConns *int   `json:"maxOpenConns"`
}

type fileTursoStorageConfig struct {
	DatabaseURL        string `json:"databaseUrl"`
	AuthTokenEncrypted string `json:"authTokenEncrypted"`
	AuthToken          string `json:"authToken"`
	PingTimeout        string `json:"pingTimeout"`
	MaxOpenConns       *int   `json:"maxOpenConns"`
	MaxIdleConns       *int   `json:"maxIdleConns"`
	ConnMaxIdleTime    string `json:"connMaxIdleTime"`
	ConnMaxLifetime    string `json:"connMaxLifetime"`
}

type fileFirestoreStorageConfig struct {
	ProjectID            string `json:"projectId"`
	DatabaseID           string `json:"databaseId"`
	CollectionPrefix     string `json:"collectionPrefix"`
	Endpoint             string `json:"endpoint"`
	CredentialsEncrypted string `json:"credentialsEncrypted"`
	Credentials          string `json:"credentials"`
	Timeout              string `json:"timeout"`
}

type fileCacheConfig struct {
	Enabled    *bool  `json:"enabled"`
	TTL        string `json:"ttl"`
	MaxEntries *int   `json:"maxEntries"`
}

type fileFallbackConfig struct {
	Enabled *bool  `json:"enabled"`
	File    string `json:"file"`
}

type fileEmailConfig struct {
	Enabled        *bool  `json:"enabled"`
	Provider       string `json:"provider"`
	From           string `json:"from"`
	To             string `json:"to"`
	NotifyCustomer *bool  `json:"notifyCustomer"`
	Timeout        string `json:"timeout"`
}

type fileWhatsAppConfig struct {
	Enabled          *bool  `json:"enabled"`
	Provider         string `json:"provider"`
	To               string `json:"to"`
	NotifyCustomer   *bool  `json:"notifyCustomer"`
	Timeout          string `json:"timeout"`
	MetaAPIVersion   string `json:"metaApiVersion"`
	TemplateLanguage string `json:"templateLanguage"`
	CustomerTemplate string `json:"customerTemplate"`
}

func Default(rootDir string) ServiceConfig {
	dataDir := filepath.Join(rootDir, DefaultDataDir)
	return ServiceConfig{
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: DefaultPort,
		},
		Storage: StorageConfig{
			Driver:  DefaultStorageDriver,
			DataDir: dataDir,
			SQLite: SQLiteStorageConfig{
				DataDir:      dataDir,
				FileName:     sqlite.DefaultFileName,
				JournalMode:  sqlite.DefaultJournalMode,
				BusyTimeout:  sqlite.DefaultBusyTimeout,
				ForeignKeys:  true,
				MaxOpenConns: sqlite.DefaultMaxOpenConns,
			},
			Turso: TursoStorageConfig{
				PingTimeout:     turso.DefaultPingTimeout,
				MaxOpenConns:    turso.DefaultMaxOpenConns,
				MaxIdleConns:    turso.DefaultMaxIdleConns,
				ConnMaxIdleTime: turso.DefaultConnMaxIdleTime,
			},
			Firestore: FirestoreStorageConfig{
				DatabaseID: firestore.DefaultDatabaseID,
				Timeout:    firestore.DefaultTimeout,
			},
		},
		Cache: CacheConfig{
			Enabled:    DefaultCacheEnabled,
			TTL:        DefaultCacheTTL,
			MaxEntries: DefaultCacheMaxEntries,
		},
		Fallback: FallbackConfig{
			Enabled: DefaultFallbackEnabled,
			File:    filepath.Join(rootDir, DefaultFallbackFile),
		},
		Email: EmailConfig{
			Enabled:        DefaultEmailEnabled,
			Provider:       DefaultEmailProvider,
			NotifyCustomer: DefaultEmailNotifyCustomer,
			Timeout:        DefaultEmailTimeout,
		},
		WhatsApp: WhatsAppConfig{
			Enabled:          DefaultWhatsAppEnabled,
			Provider:         DefaultWhatsAppProvider,
			NotifyCustomer:   DefaultWhatsAppNotifyCustomer,
			Timeout:          DefaultWhatsAppTimeout,
			MetaAPIVersion:   DefaultWhatsAppMetaAPIVersion,
			TemplateLanguage: DefaultWhatsAppTemplateLanguage,
		},
	}
}

func Load(rootDir string) (ServiceConfig, error) {
	return LoadWithEnv(rootDir, os.Getenv)
}

func LoadWithEnv(rootDir string, getenv func(string) string) (ServiceConfig, error) {
	cfg := Default(rootDir)

	cfg.IsProduction = strings.EqualFold(getenv("APP_ENV"), "production") ||
		strings.EqualFold(getenv("NODE_ENV"), "production") ||
		strings.TrimSpace(getenv("RENDER")) != ""

	cfg.AdminUsername = getenv("ADMIN_USERNAME")
	cfg.AdminPassword = getenv("ADMIN_PASSWORD")

	// Resolve optional service config JSON file (default: <rootDir>/service-config.json)
	explicitPath := strings.TrimSpace(getenv("SERVICE_CONFIG"))
	configPath := explicitPath
	if configPath == "" {
		configPath = filepath.Join(rootDir, DefaultServiceConfigFile)
	} else if !filepath.IsAbs(configPath) {
		configPath = filepath.Join(rootDir, configPath)
	}

	hostConfigured := false
	storageDriverExplicit := false

	raw, err := os.ReadFile(configPath)
	if err != nil {
		if explicitPath != "" || !errors.Is(err, os.ErrNotExist) {
			return ServiceConfig{}, fmt.Errorf("read service config %q: %w", configPath, err)
		}
	} else {
		var fc fileServiceConfig
		if err := json.Unmarshal(raw, &fc); err != nil {
			return ServiceConfig{}, fmt.Errorf("parse service config %q: %w", configPath, err)
		}
		cfg.ConfigPath = configPath

		if fc.Server != nil {
			if h := strings.TrimSpace(fc.Server.Host); h != "" {
				cfg.Server.Host = h
				hostConfigured = true
			}
			if p := strings.TrimSpace(fc.Server.Port); p != "" {
				cfg.Server.Port = p
			}
		}
		if fc.Storage != nil {
			if drv := strings.TrimSpace(fc.Storage.Driver); drv != "" {
				normalized, err := store.NormalizeDriver(drv)
				if err != nil {
					return ServiceConfig{}, fmt.Errorf("invalid storage.driver in %q: %w", configPath, err)
				}
				cfg.Storage.Driver = normalized
				storageDriverExplicit = true
			}
			if d := strings.TrimSpace(fc.Storage.DataDir); d != "" {
				resolved := resolvePath(rootDir, d)
				cfg.Storage.DataDir = resolved
				cfg.Storage.SQLite.DataDir = resolved
			}

			// Legacy flat Turso fields (still supported when nested storage.turso is omitted).
			if u := strings.TrimSpace(fc.Storage.DatabaseURL); u != "" {
				cfg.Storage.Turso.DatabaseURL = u
			}
			if tok := strings.TrimSpace(fc.Storage.AuthToken); tok != "" {
				if !secretbox.IsEncrypted(tok) {
					return ServiceConfig{}, fmt.Errorf("storage.authToken in %q must be encrypted (%s...); run 'go run ./cmd/server secret encrypt' and store the encrypted value in storage.turso.authTokenEncrypted", configPath, secretbox.Prefix)
				}
				cfg.Storage.Turso.EncryptedAuthToken = tok
				cfg.Storage.Turso.AuthTokenSource = "service-config.json"
			}
			if tok := strings.TrimSpace(fc.Storage.AuthTokenEncrypted); tok != "" {
				if !secretbox.IsEncrypted(tok) {
					return ServiceConfig{}, fmt.Errorf("storage.authTokenEncrypted in %q must be encrypted (%s...); run 'go run ./cmd/server secret encrypt'", configPath, secretbox.Prefix)
				}
				cfg.Storage.Turso.EncryptedAuthToken = tok
				cfg.Storage.Turso.AuthTokenSource = "service-config.json"
			}

			if sc := fc.Storage.SQLite; sc != nil {
				if d := strings.TrimSpace(sc.DataDir); d != "" {
					cfg.Storage.SQLite.DataDir = resolvePath(rootDir, d)
				}
				if fn := strings.TrimSpace(sc.FileName); fn != "" {
					cfg.Storage.SQLite.FileName = fn
				}
				if jm := strings.TrimSpace(sc.JournalMode); jm != "" {
					cfg.Storage.SQLite.JournalMode = jm
				}
				if bt := strings.TrimSpace(sc.BusyTimeout); bt != "" {
					d, err := parsePositiveDuration(bt)
					if err != nil {
						return ServiceConfig{}, fmt.Errorf("invalid storage.sqlite.busyTimeout in %q: %w", configPath, err)
					}
					cfg.Storage.SQLite.BusyTimeout = d
				}
				if sc.ForeignKeys != nil {
					cfg.Storage.SQLite.ForeignKeys = *sc.ForeignKeys
				}
				if sc.MaxOpenConns != nil {
					cfg.Storage.SQLite.MaxOpenConns = *sc.MaxOpenConns
				}
			}

			if tc := fc.Storage.Turso; tc != nil {
				if u := strings.TrimSpace(tc.DatabaseURL); u != "" {
					cfg.Storage.Turso.DatabaseURL = u
				}
				if tok := strings.TrimSpace(tc.AuthToken); tok != "" {
					if !secretbox.IsEncrypted(tok) {
						return ServiceConfig{}, fmt.Errorf("storage.turso.authToken in %q must be encrypted (%s...); store the encrypted value in storage.turso.authTokenEncrypted", configPath, secretbox.Prefix)
					}
					cfg.Storage.Turso.EncryptedAuthToken = tok
					cfg.Storage.Turso.AuthTokenSource = "service-config.json"
				}
				if tok := strings.TrimSpace(tc.AuthTokenEncrypted); tok != "" {
					if !secretbox.IsEncrypted(tok) {
						return ServiceConfig{}, fmt.Errorf("storage.turso.authTokenEncrypted in %q must be encrypted (%s...); run 'go run ./cmd/server secret encrypt'", configPath, secretbox.Prefix)
					}
					cfg.Storage.Turso.EncryptedAuthToken = tok
					cfg.Storage.Turso.AuthTokenSource = "service-config.json"
				}
				if pt := strings.TrimSpace(tc.PingTimeout); pt != "" {
					d, err := parsePositiveDuration(pt)
					if err != nil {
						return ServiceConfig{}, fmt.Errorf("invalid storage.turso.pingTimeout in %q: %w", configPath, err)
					}
					cfg.Storage.Turso.PingTimeout = d
				}
				if tc.MaxOpenConns != nil {
					cfg.Storage.Turso.MaxOpenConns = *tc.MaxOpenConns
				}
				if tc.MaxIdleConns != nil {
					cfg.Storage.Turso.MaxIdleConns = *tc.MaxIdleConns
				}
				if cmi := strings.TrimSpace(tc.ConnMaxIdleTime); cmi != "" {
					d, err := parsePositiveDuration(cmi)
					if err != nil {
						return ServiceConfig{}, fmt.Errorf("invalid storage.turso.connMaxIdleTime in %q: %w", configPath, err)
					}
					cfg.Storage.Turso.ConnMaxIdleTime = d
				} else if cml := strings.TrimSpace(tc.ConnMaxLifetime); cml != "" {
					d, err := parsePositiveDuration(cml)
					if err != nil {
						return ServiceConfig{}, fmt.Errorf("invalid storage.turso.connMaxLifetime in %q: %w", configPath, err)
					}
					cfg.Storage.Turso.ConnMaxIdleTime = d
				}
			}

			if fsCfg := fc.Storage.Firestore; fsCfg != nil {
				if p := strings.TrimSpace(fsCfg.ProjectID); p != "" {
					cfg.Storage.Firestore.ProjectID = p
				}
				if db := strings.TrimSpace(fsCfg.DatabaseID); db != "" {
					cfg.Storage.Firestore.DatabaseID = db
				}
				if pref := strings.TrimSpace(fsCfg.CollectionPrefix); pref != "" {
					cfg.Storage.Firestore.CollectionPrefix = pref
				}
				if ep := strings.TrimSpace(fsCfg.Endpoint); ep != "" {
					cfg.Storage.Firestore.Endpoint = normalizeFirestoreEndpoint(ep)
				}
				if creds := strings.TrimSpace(fsCfg.Credentials); creds != "" {
					if !secretbox.IsEncrypted(creds) {
						return ServiceConfig{}, fmt.Errorf("storage.firestore.credentials in %q must be encrypted (%s...); store the encrypted value in storage.firestore.credentialsEncrypted", configPath, secretbox.Prefix)
					}
					cfg.Storage.Firestore.EncryptedCredentials = creds
					cfg.Storage.Firestore.CredentialsSource = "service-config.json"
				}
				if creds := strings.TrimSpace(fsCfg.CredentialsEncrypted); creds != "" {
					if !secretbox.IsEncrypted(creds) {
						return ServiceConfig{}, fmt.Errorf("storage.firestore.credentialsEncrypted in %q must be encrypted (%s...); run 'go run ./cmd/server secret encrypt'", configPath, secretbox.Prefix)
					}
					cfg.Storage.Firestore.EncryptedCredentials = creds
					cfg.Storage.Firestore.CredentialsSource = "service-config.json"
				}
				if t := strings.TrimSpace(fsCfg.Timeout); t != "" {
					d, err := parsePositiveDuration(t)
					if err != nil {
						return ServiceConfig{}, fmt.Errorf("invalid storage.firestore.timeout in %q: %w", configPath, err)
					}
					cfg.Storage.Firestore.Timeout = d
				}
			}
		}
		if fc.Cache != nil {
			if fc.Cache.Enabled != nil {
				cfg.Cache.Enabled = *fc.Cache.Enabled
			}
			if ttlStr := strings.TrimSpace(fc.Cache.TTL); ttlStr != "" {
				ttl, err := parsePositiveDuration(ttlStr)
				if err != nil {
					return ServiceConfig{}, fmt.Errorf("invalid cache.ttl in %q: %w", configPath, err)
				}
				cfg.Cache.TTL = ttl
			}
			if fc.Cache.MaxEntries != nil {
				if *fc.Cache.MaxEntries < 0 {
					return ServiceConfig{}, fmt.Errorf("invalid cache.maxEntries in %q: must be >= 0", configPath)
				}
				cfg.Cache.MaxEntries = *fc.Cache.MaxEntries
			}
		}
		if fc.Fallback != nil {
			if fc.Fallback.Enabled != nil {
				cfg.Fallback.Enabled = *fc.Fallback.Enabled
			}
			if f := strings.TrimSpace(fc.Fallback.File); f != "" {
				cfg.Fallback.File = resolvePath(rootDir, f)
			}
		}
		emailFileCfg := fc.Email
		if fc.Notifications != nil && fc.Notifications.Email != nil {
			emailFileCfg = fc.Notifications.Email
		}
		if emailFileCfg != nil {
			if emailFileCfg.Enabled != nil {
				cfg.Email.Enabled = *emailFileCfg.Enabled
			}
			if p := strings.TrimSpace(emailFileCfg.Provider); p != "" {
				provider, err := normalizeEmailProvider(p)
				if err != nil {
					return ServiceConfig{}, fmt.Errorf("invalid email.provider in %q: %w", configPath, err)
				}
				cfg.Email.Provider = provider
			}
			if f := strings.TrimSpace(emailFileCfg.From); f != "" {
				cfg.Email.From = f
			}
			if to := strings.TrimSpace(emailFileCfg.To); to != "" {
				cfg.Email.To = to
			}
			if emailFileCfg.NotifyCustomer != nil {
				cfg.Email.NotifyCustomer = *emailFileCfg.NotifyCustomer
			}
			if t := strings.TrimSpace(emailFileCfg.Timeout); t != "" {
				d, err := parsePositiveDuration(t)
				if err != nil {
					return ServiceConfig{}, fmt.Errorf("invalid email.timeout in %q: %w", configPath, err)
				}
				cfg.Email.Timeout = d
			}
		}
		waFileCfg := fc.WhatsApp
		if fc.Notifications != nil && fc.Notifications.WhatsApp != nil {
			waFileCfg = fc.Notifications.WhatsApp
		}
		if waFileCfg != nil {
			if waFileCfg.Enabled != nil {
				cfg.WhatsApp.Enabled = *waFileCfg.Enabled
			}
			if p := strings.TrimSpace(waFileCfg.Provider); p != "" {
				provider, err := normalizeWhatsAppProvider(p)
				if err != nil {
					return ServiceConfig{}, fmt.Errorf("invalid whatsapp.provider in %q: %w", configPath, err)
				}
				cfg.WhatsApp.Provider = provider
			}
			if to := strings.TrimSpace(waFileCfg.To); to != "" {
				cfg.WhatsApp.To = to
			}
			if waFileCfg.NotifyCustomer != nil {
				cfg.WhatsApp.NotifyCustomer = *waFileCfg.NotifyCustomer
			}
			if t := strings.TrimSpace(waFileCfg.Timeout); t != "" {
				d, err := parsePositiveDuration(t)
				if err != nil {
					return ServiceConfig{}, fmt.Errorf("invalid whatsapp.timeout in %q: %w", configPath, err)
				}
				cfg.WhatsApp.Timeout = d
			}
			if v := strings.TrimSpace(waFileCfg.MetaAPIVersion); v != "" {
				cfg.WhatsApp.MetaAPIVersion = v
			}
			if lang := strings.TrimSpace(waFileCfg.TemplateLanguage); lang != "" {
				cfg.WhatsApp.TemplateLanguage = lang
			}
			if tmpl := strings.TrimSpace(waFileCfg.CustomerTemplate); tmpl != "" {
				cfg.WhatsApp.CustomerTemplate = tmpl
			}
		}
	}

	// Environment variable overrides take precedence over service-config.json
	envPort := strings.TrimSpace(getenv("PORT"))
	if envPort != "" {
		cfg.Server.Port = envPort
	}
	if envHost := strings.TrimSpace(getenv("HOST")); envHost != "" {
		cfg.Server.Host = envHost
		hostConfigured = true
	}
	if !hostConfigured {
		if cfg.IsProduction || envPort != "" {
			cfg.Server.Host = "0.0.0.0"
		} else {
			cfg.Server.Host = "127.0.0.1"
		}
	}

	if envDataDir := strings.TrimSpace(getenv("DATA_DIR")); envDataDir != "" {
		resolved := resolvePath(rootDir, envDataDir)
		cfg.Storage.DataDir = resolved
		cfg.Storage.SQLite.DataDir = resolved
	}
	if envDriver, envDriverKey := firstNonEmptyEnvWithName(getenv, "STORE_DRIVER", "DB_DRIVER"); envDriver != "" {
		normalized, err := store.NormalizeDriver(envDriver)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid %s=%q: %w", envDriverKey, envDriver, err)
		}
		cfg.Storage.Driver = normalized
		storageDriverExplicit = true
	}

	// SQLite environment overrides
	if v := strings.TrimSpace(getenv("SQLITE_FILE")); v != "" {
		cfg.Storage.SQLite.FileName = v
	}
	if v := strings.TrimSpace(getenv("SQLITE_JOURNAL_MODE")); v != "" {
		cfg.Storage.SQLite.JournalMode = v
	}
	if v := strings.TrimSpace(getenv("SQLITE_BUSY_TIMEOUT")); v != "" {
		d, err := parsePositiveDuration(v)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid SQLITE_BUSY_TIMEOUT=%q: %w", v, err)
		}
		cfg.Storage.SQLite.BusyTimeout = d
	}
	if v := strings.TrimSpace(getenv("SQLITE_MAX_OPEN_CONNS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return ServiceConfig{}, fmt.Errorf("invalid SQLITE_MAX_OPEN_CONNS=%q: must be a positive integer", v)
		}
		cfg.Storage.SQLite.MaxOpenConns = n
	}

	// Turso / libSQL environment overrides
	if envDBURL := firstNonEmptyEnv(getenv, "TURSO_DATABASE_URL", "DATABASE_URL"); envDBURL != "" {
		cfg.Storage.Turso.DatabaseURL = envDBURL
	}
	if envTok, envName := firstNonEmptyEnvWithName(getenv, "TURSO_AUTH_TOKEN", "TURSO_AUTH_TOKEN_ENCRYPTED", "DATABASE_AUTH_TOKEN"); envTok != "" {
		cfg.Storage.Turso.EncryptedAuthToken = envTok
		cfg.Storage.Turso.AuthTokenSource = envName
	}
	if v := strings.TrimSpace(getenv("TURSO_PING_TIMEOUT")); v != "" {
		d, err := parsePositiveDuration(v)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid TURSO_PING_TIMEOUT=%q: %w", v, err)
		}
		cfg.Storage.Turso.PingTimeout = d
	}

	// Google Cloud Firestore environment overrides
	if v := firstNonEmptyEnv(getenv, "FIRESTORE_PROJECT_ID", "GOOGLE_CLOUD_PROJECT"); v != "" {
		cfg.Storage.Firestore.ProjectID = v
	}
	if v := strings.TrimSpace(getenv("FIRESTORE_DATABASE_ID")); v != "" {
		cfg.Storage.Firestore.DatabaseID = v
	}
	if v := strings.TrimSpace(getenv("FIRESTORE_COLLECTION_PREFIX")); v != "" {
		cfg.Storage.Firestore.CollectionPrefix = v
	}
	if v := firstNonEmptyEnv(getenv, "FIRESTORE_ENDPOINT", "FIRESTORE_EMULATOR_HOST"); v != "" {
		cfg.Storage.Firestore.Endpoint = normalizeFirestoreEndpoint(v)
	}
	if v, name := firstNonEmptyEnvWithName(getenv, "FIRESTORE_CREDENTIALS", "FIRESTORE_CREDENTIALS_ENCRYPTED"); v != "" {
		cfg.Storage.Firestore.EncryptedCredentials = v
		cfg.Storage.Firestore.CredentialsSource = name
	}
	if v := strings.TrimSpace(getenv("FIRESTORE_TIMEOUT")); v != "" {
		d, err := parsePositiveDuration(v)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid FIRESTORE_TIMEOUT=%q: %w", v, err)
		}
		cfg.Storage.Firestore.Timeout = d
	}

	cfg.Storage.EncryptionKey = firstNonEmptyEnv(getenv, "SECRET_ENCRYPTION_KEY", "TURSO_TOKEN_ENCRYPTION_KEY")

	// Auto-select remote backend when driver was not explicitly specified.
	if !storageDriverExplicit {
		switch {
		case cfg.Storage.Turso.DatabaseURL != "":
			cfg.Storage.Driver = StorageDriverTurso
		case cfg.Storage.Firestore.ProjectID != "":
			cfg.Storage.Driver = StorageDriverFirestore
		}
	}

	// Delegate property validation for the selected store implementation to internal/store/factory.
	if err := factory.Validate(cfg.Storage.FactoryOptions("")...); err != nil {
		return ServiceConfig{}, err
	}

	if envCacheEnabled := strings.TrimSpace(getenv("CACHE_ENABLED")); envCacheEnabled != "" {
		enabled, err := parseBool(envCacheEnabled)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid CACHE_ENABLED=%q: %w", envCacheEnabled, err)
		}
		cfg.Cache.Enabled = enabled
	}
	if envCacheTTL := strings.TrimSpace(getenv("CACHE_TTL")); envCacheTTL != "" {
		ttl, err := parsePositiveDuration(envCacheTTL)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid CACHE_TTL=%q: %w", envCacheTTL, err)
		}
		cfg.Cache.TTL = ttl
	}
	if envMaxEntries := strings.TrimSpace(getenv("CACHE_MAX_ENTRIES")); envMaxEntries != "" {
		n, err := strconv.Atoi(envMaxEntries)
		if err != nil || n < 0 {
			return ServiceConfig{}, fmt.Errorf("invalid CACHE_MAX_ENTRIES=%q: must be a non-negative integer", envMaxEntries)
		}
		cfg.Cache.MaxEntries = n
	}

	if envFallbackEnabled := strings.TrimSpace(getenv("FALLBACK_ENABLED")); envFallbackEnabled != "" {
		enabled, err := parseBool(envFallbackEnabled)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid FALLBACK_ENABLED=%q: %w", envFallbackEnabled, err)
		}
		cfg.Fallback.Enabled = enabled
	}
	if envFallbackFile := strings.TrimSpace(getenv("FALLBACK_FILE")); envFallbackFile != "" {
		cfg.Fallback.File = resolvePath(rootDir, envFallbackFile)
	}

	if envEmailEnabled := strings.TrimSpace(getenv("EMAIL_ENABLED")); envEmailEnabled != "" {
		enabled, err := parseBool(envEmailEnabled)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid EMAIL_ENABLED=%q: %w", envEmailEnabled, err)
		}
		cfg.Email.Enabled = enabled
	}
	if envEmailProvider := strings.TrimSpace(getenv("EMAIL_PROVIDER")); envEmailProvider != "" {
		provider, err := normalizeEmailProvider(envEmailProvider)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid EMAIL_PROVIDER=%q: %w", envEmailProvider, err)
		}
		cfg.Email.Provider = provider
	}
	if envEmailFrom := strings.TrimSpace(getenv("EMAIL_FROM")); envEmailFrom != "" {
		cfg.Email.From = envEmailFrom
	}
	if envEmailTo := strings.TrimSpace(getenv("EMAIL_TO")); envEmailTo != "" {
		cfg.Email.To = envEmailTo
	}
	if envNotifyCust := strings.TrimSpace(getenv("EMAIL_NOTIFY_CUSTOMER")); envNotifyCust != "" {
		v, err := parseBool(envNotifyCust)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid EMAIL_NOTIFY_CUSTOMER=%q: %w", envNotifyCust, err)
		}
		cfg.Email.NotifyCustomer = v
	}
	if envEmailTimeout := strings.TrimSpace(getenv("EMAIL_TIMEOUT")); envEmailTimeout != "" {
		d, err := parsePositiveDuration(envEmailTimeout)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid EMAIL_TIMEOUT=%q: %w", envEmailTimeout, err)
		}
		cfg.Email.Timeout = d
	}

	// Credentials are read strictly from environment variables (never from service-config.json).
	if envAPIKey := strings.TrimSpace(getenv("EMAIL_API_KEY")); envAPIKey != "" {
		cfg.Email.APIKey = envAPIKey
	}
	if envClientID := strings.TrimSpace(getenv("GMAIL_CLIENT_ID")); envClientID != "" {
		cfg.Email.GmailClientID = envClientID
	}
	if envClientSecret := strings.TrimSpace(getenv("GMAIL_CLIENT_SECRET")); envClientSecret != "" {
		cfg.Email.GmailClientSecret = envClientSecret
	}
	if envRefreshToken := strings.TrimSpace(getenv("GMAIL_REFRESH_TOKEN")); envRefreshToken != "" {
		cfg.Email.GmailRefreshToken = envRefreshToken
	}

	if envWAEnabled := strings.TrimSpace(getenv("WHATSAPP_ENABLED")); envWAEnabled != "" {
		enabled, err := parseBool(envWAEnabled)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid WHATSAPP_ENABLED=%q: %w", envWAEnabled, err)
		}
		cfg.WhatsApp.Enabled = enabled
	}
	if envWAProvider := strings.TrimSpace(getenv("WHATSAPP_PROVIDER")); envWAProvider != "" {
		provider, err := normalizeWhatsAppProvider(envWAProvider)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid WHATSAPP_PROVIDER=%q: %w", envWAProvider, err)
		}
		cfg.WhatsApp.Provider = provider
	}
	if envWATo := strings.TrimSpace(getenv("WHATSAPP_TO")); envWATo != "" {
		cfg.WhatsApp.To = envWATo
	}
	if envWANotifyCust := strings.TrimSpace(getenv("WHATSAPP_NOTIFY_CUSTOMER")); envWANotifyCust != "" {
		v, err := parseBool(envWANotifyCust)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid WHATSAPP_NOTIFY_CUSTOMER=%q: %w", envWANotifyCust, err)
		}
		cfg.WhatsApp.NotifyCustomer = v
	}
	if envWATimeout := strings.TrimSpace(getenv("WHATSAPP_TIMEOUT")); envWATimeout != "" {
		d, err := parsePositiveDuration(envWATimeout)
		if err != nil {
			return ServiceConfig{}, fmt.Errorf("invalid WHATSAPP_TIMEOUT=%q: %w", envWATimeout, err)
		}
		cfg.WhatsApp.Timeout = d
	}
	if envWAMetaVer := strings.TrimSpace(getenv("WHATSAPP_META_API_VERSION")); envWAMetaVer != "" {
		cfg.WhatsApp.MetaAPIVersion = envWAMetaVer
	}
	if envWATmplLang := strings.TrimSpace(getenv("WHATSAPP_TEMPLATE_LANGUAGE")); envWATmplLang != "" {
		cfg.WhatsApp.TemplateLanguage = envWATmplLang
	}
	if envWACustTmpl := strings.TrimSpace(getenv("WHATSAPP_CUSTOMER_TEMPLATE")); envWACustTmpl != "" {
		cfg.WhatsApp.CustomerTemplate = envWACustTmpl
	}

	// WhatsApp credentials are read strictly from environment variables (never from service-config.json).
	if v := strings.TrimSpace(getenv("WHATSAPP_META_ACCESS_TOKEN")); v != "" {
		cfg.WhatsApp.MetaAccessToken = v
	}
	if v := strings.TrimSpace(getenv("WHATSAPP_META_PHONE_NUMBER_ID")); v != "" {
		cfg.WhatsApp.MetaPhoneNumberID = v
	}
	if v := strings.TrimSpace(getenv("WHATSAPP_TWILIO_ACCOUNT_SID")); v != "" {
		cfg.WhatsApp.TwilioAccountSID = v
	}
	if v := strings.TrimSpace(getenv("WHATSAPP_TWILIO_AUTH_TOKEN")); v != "" {
		cfg.WhatsApp.TwilioAuthToken = v
	}
	if v := strings.TrimSpace(getenv("WHATSAPP_TWILIO_FROM")); v != "" {
		cfg.WhatsApp.TwilioFrom = v
	}

	return cfg, nil
}

func firstNonEmptyEnv(getenv func(string) string, keys ...string) string {
	val, _ := firstNonEmptyEnvWithName(getenv, keys...)
	return val
}

func firstNonEmptyEnvWithName(getenv func(string) string, keys ...string) (string, string) {
	for _, k := range keys {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v, k
		}
	}
	return "", ""
}

func normalizeFirestoreEndpoint(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		return "http://" + raw
	}
	return raw
}

func normalizeEmailProvider(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case EmailProviderResend:
		return EmailProviderResend, nil
	case EmailProviderBrevo:
		return EmailProviderBrevo, nil
	case EmailProviderGmailAPI, "gmail-api", "gmail":
		return EmailProviderGmailAPI, nil
	default:
		return "", errors.New("expected one of: brevo, resend, gmail_api")
	}
}

func normalizeWhatsAppProvider(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case WhatsAppProviderMeta, "meta_cloud", "meta-cloud", "cloud_api", "cloud-api":
		return WhatsAppProviderMeta, nil
	case WhatsAppProviderTwilio, "twilio_whatsapp", "twilio-whatsapp":
		return WhatsAppProviderTwilio, nil
	default:
		return "", errors.New("expected one of: meta, twilio")
	}
}

func resolvePath(rootDir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(rootDir, p)
}

func parsePositiveDuration(raw string) (time.Duration, error) {
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, err
	}
	if d <= 0 {
		return 0, errors.New("duration must be positive")
	}
	return d, nil
}

func parseBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "t", "yes", "y", "on":
		return true, nil
	case "0", "false", "f", "no", "n", "off":
		return false, nil
	default:
		return false, errors.New("expected true/false")
	}
}
