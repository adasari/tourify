package turso

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	libsql "github.com/tursodatabase/libsql-client-go/libsql"

	"boat-tourism/internal/secretbox"
	"boat-tourism/internal/store"
	"boat-tourism/internal/store/sqlengine"
)

const (
	Driver                 = store.DriverTurso
	DefaultPingTimeout     = 15 * time.Second
	DefaultMaxOpenConns    = 10
	DefaultMaxIdleConns    = 5
	DefaultConnMaxIdleTime = 20 * time.Second
)

var _ store.Store = (*Store)(nil)

// Props holds configuration properties specific to the Turso / libSQL store implementation.
// Auth tokens MUST be supplied encrypted (enc:v1:...) and decrypted via EncryptionKey during validation.
type Props struct {
	DatabaseURL        string
	EncryptedAuthToken string
	AuthTokenSource    string
	EncryptionKey      string
	SeedConfigPath     string
	PingTimeout        time.Duration
	MaxOpenConns       int
	MaxIdleConns       int
	ConnMaxIdleTime    time.Duration

	resolvedAuthToken string
}

// Option configures Turso Props using the functional options pattern.
type Option = store.Option[Props]

// DefaultProps returns baseline defaults for a remote Turso / libSQL connection.
func DefaultProps() Props {
	return Props{
		PingTimeout:     DefaultPingTimeout,
		MaxOpenConns:    DefaultMaxOpenConns,
		MaxIdleConns:    DefaultMaxIdleConns,
		ConnMaxIdleTime: DefaultConnMaxIdleTime,
	}
}

// WithDatabaseURL sets the Turso / libSQL database URL (e.g., libsql://db-org.turso.io).
func WithDatabaseURL(rawURL string) Option {
	return func(p *Props) error {
		p.DatabaseURL = strings.TrimSpace(rawURL)
		return nil
	}
}

// WithEncryptedAuthToken sets the encrypted Turso auth token (enc:v1:...) and its non-secret source label.
func WithEncryptedAuthToken(encryptedToken, source string) Option {
	return func(p *Props) error {
		p.EncryptedAuthToken = strings.TrimSpace(encryptedToken)
		if trimmed := strings.TrimSpace(source); trimmed != "" {
			p.AuthTokenSource = trimmed
		}
		return nil
	}
}

// WithEncryptionKey sets the master key used to decrypt EncryptedAuthToken.
func WithEncryptionKey(key string) Option {
	return func(p *Props) error {
		p.EncryptionKey = strings.TrimSpace(key)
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

// WithPingTimeout configures the startup connectivity timeout.
func WithPingTimeout(d time.Duration) Option {
	return func(p *Props) error {
		p.PingTimeout = d
		return nil
	}
}

// WithPool configures connection pool sizing and idle timeout for Turso HTTP streams.
func WithPool(maxOpen, maxIdle int, connMaxIdleTime time.Duration) Option {
	return func(p *Props) error {
		p.MaxOpenConns = maxOpen
		p.MaxIdleConns = maxIdle
		p.ConnMaxIdleTime = connMaxIdleTime
		return nil
	}
}

// Validate checks all Turso / libSQL properties, including strict encrypted-token verification,
// without opening a network connection.
func (p *Props) Validate() error {
	errs := store.NewValidationErrors(Driver)
	p.resolvedAuthToken = ""

	isLoopback := false
	if p.DatabaseURL == "" {
		errs.Add("databaseUrl", "requires storage.turso.databaseUrl or TURSO_DATABASE_URL")
	} else {
		loopback, urlErr := validateDatabaseURL(p.DatabaseURL)
		if urlErr != nil {
			errs.Add("databaseUrl", urlErr.Error())
		} else {
			isLoopback = loopback
		}
	}

	sourceLabel := p.AuthTokenSource
	if sourceLabel == "" {
		sourceLabel = "authToken"
	}

	if p.EncryptedAuthToken != "" {
		if !secretbox.IsEncrypted(p.EncryptedAuthToken) {
			errs.Addf("authToken", "%s must be encrypted (%s...); run 'SECRET_ENCRYPTION_KEY=<key> go run ./cmd/server secret encrypt'", sourceLabel, secretbox.Prefix)
		} else if p.EncryptionKey == "" {
			errs.Addf("encryptionKey", "SECRET_ENCRYPTION_KEY is required to decrypt %s", sourceLabel)
		} else {
			plain, err := secretbox.Decrypt(p.EncryptedAuthToken, p.EncryptionKey)
			if err != nil {
				errs.Addf("authToken", "decrypt %s: %v", sourceLabel, err)
			} else {
				p.resolvedAuthToken = plain
			}
		}
	} else if p.DatabaseURL != "" && !isLoopback && !errs.HasErrors() {
		errs.Addf("authToken", "remote Turso URL (%s) requires an encrypted auth token (%s...) via TURSO_AUTH_TOKEN or storage.turso.authTokenEncrypted", secretbox.RedactURL(p.DatabaseURL), secretbox.Prefix)
	}

	if p.PingTimeout <= 0 {
		errs.Add("pingTimeout", "must be > 0")
	}
	if p.MaxOpenConns < 1 {
		errs.Add("maxOpenConns", "must be >= 1")
	}
	if p.MaxIdleConns < 0 {
		errs.Add("maxIdleConns", "must be >= 0")
	}
	if p.MaxOpenConns >= 1 && p.MaxIdleConns > p.MaxOpenConns {
		errs.Add("maxIdleConns", "must be <= maxOpenConns")
	}
	if p.ConnMaxIdleTime < 0 {
		errs.Add("connMaxIdleTime", "must be >= 0")
	}

	return errs.Err()
}

// Validate applies functional options and validates Turso properties without connecting over the network.
func Validate(opts ...Option) error {
	_, err := store.ApplyOptions(DefaultProps(), opts...)
	return err
}

// Store is the remote Turso / libSQL implementation of store.Store.
type Store struct {
	*sqlengine.Engine
	props Props
}

// New validates functional options, connects to Turso via Hrana v2, pings, migrates, and seeds if empty.
func New(opts ...Option) (*Store, error) {
	props, err := store.ApplyOptions(DefaultProps(), opts...)
	if err != nil {
		return nil, err
	}

	connectorOpts := make([]libsql.Option, 0, 1)
	if props.resolvedAuthToken != "" {
		connectorOpts = append(connectorOpts, libsql.WithAuthToken(props.resolvedAuthToken))
	}
	connector, err := libsql.NewConnector(props.DatabaseURL, connectorOpts...)
	if err != nil {
		return nil, fmt.Errorf("configure turso sqlite (%s): %w", secretbox.RedactURL(props.DatabaseURL), err)
	}

	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(props.MaxOpenConns)
	db.SetMaxIdleConns(props.MaxIdleConns)
	db.SetConnMaxIdleTime(props.ConnMaxIdleTime)

	ctx, cancel := context.WithTimeout(context.Background(), props.PingTimeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect turso sqlite (%s): %w", secretbox.RedactURL(props.DatabaseURL), err)
	}

	authSummary := "none (loopback)"
	if props.resolvedAuthToken != "" {
		src := props.AuthTokenSource
		if src == "" {
			src = "config"
		}
		authSummary = fmt.Sprintf("encrypted via %s", src)
	}

	info := store.Info{
		Driver:      Driver,
		DisplayName: "Remote Turso / libSQL",
		Remote:      true,
		Target:      secretbox.RedactURL(props.DatabaseURL),
		AuthSummary: authSummary,
	}
	engine, err := sqlengine.New(db, info, props.SeedConfigPath)
	if err != nil {
		return nil, err
	}

	// Scrub decrypted plaintext from the stored copy of props after connector initialization.
	props.resolvedAuthToken = ""
	props.EncryptionKey = ""
	return &Store{Engine: engine, props: props}, nil
}

func validateDatabaseURL(raw string) (bool, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return false, fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false, fmt.Errorf("URL must include a host")
	}
	if u.User != nil {
		return false, fmt.Errorf("must not embed credentials in URL; pass encrypted auth token separately")
	}
	q := u.Query()
	for _, forbidden := range []string{"authToken", "auth_token", "token", "jwt"} {
		if q.Has(forbidden) {
			return false, fmt.Errorf("must not embed plaintext %q in URL query; supply encrypted TURSO_AUTH_TOKEN instead", forbidden)
		}
	}
	isLoopback := isLoopbackHost(host)
	switch scheme {
	case "libsql", "https", "wss":
		return isLoopback, nil
	case "http", "ws":
		if !isLoopback {
			return false, fmt.Errorf("insecure scheme %q is only permitted for localhost/loopback sqld; use libsql:// or https://", u.Scheme)
		}
		return true, nil
	default:
		return false, fmt.Errorf("unsupported URL scheme %q (expected libsql://, https://, or wss://)", u.Scheme)
	}
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}
