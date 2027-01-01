package firestore

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"boat-tourism/internal/secretbox"
	"boat-tourism/internal/store"
)

const (
	Driver                  = store.DriverFirestore
	DefaultDatabaseID       = "(default)"
	DefaultEndpoint         = "https://firestore.googleapis.com"
	DefaultTokenURI         = "https://oauth2.googleapis.com/token"
	DefaultCollectionPrefix = "tourify_"
	DefaultTimeout          = 15 * time.Second
)

var (
	reGCPProjectID      = regexp.MustCompile(`^[a-z][a-z0-9-]{3,29}$`)
	reEmulatorProjectID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{1,62}$`)
	reCollectionPrefix  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)
)

// parsedCredentials holds validated GCP credentials decrypted from EncryptedCredentials.
type parsedCredentials struct {
	ClientEmail string
	PrivateKey  *rsa.PrivateKey
	TokenURI    string
	AccessToken string
	Mode        string // "service_account", "bearer_token", or "emulator"
}

// Props holds configuration properties specific to the Google Cloud Firestore store implementation.
// Credentials MUST be supplied encrypted (enc:v1:...) and decrypted via EncryptionKey during validation.
type Props struct {
	ProjectID            string
	DatabaseID           string
	CollectionPrefix     string
	Endpoint             string
	EncryptedCredentials string
	CredentialsSource    string
	EncryptionKey        string
	SeedConfigPath       string
	Timeout              time.Duration
	HTTPClient           *http.Client

	resolvedCreds parsedCredentials
}

// Option configures Firestore Props using the functional options pattern.
type Option = store.Option[Props]

// DefaultProps returns baseline defaults for a Google Cloud Firestore connection.
func DefaultProps() Props {
	return Props{
		DatabaseID:       DefaultDatabaseID,
		CollectionPrefix: DefaultCollectionPrefix,
		Endpoint:         DefaultEndpoint,
		Timeout:          DefaultTimeout,
	}
}

// WithProjectID sets the Google Cloud / Firebase project ID.
func WithProjectID(projectID string) Option {
	return func(p *Props) error {
		p.ProjectID = strings.TrimSpace(projectID)
		return nil
	}
}

// WithDatabaseID sets the Firestore database ID (default "(default)").
func WithDatabaseID(databaseID string) Option {
	return func(p *Props) error {
		if trimmed := strings.TrimSpace(databaseID); trimmed != "" {
			p.DatabaseID = trimmed
		}
		return nil
	}
}

// WithCollectionPrefix sets the prefix applied to Firestore collection names (e.g. "tourify_").
func WithCollectionPrefix(prefix string) Option {
	return func(p *Props) error {
		p.CollectionPrefix = strings.TrimSpace(prefix)
		return nil
	}
}

// WithEndpoint overrides the Firestore REST API base URL (e.g. http://127.0.0.1:8080 for emulator).
func WithEndpoint(rawURL string) Option {
	return func(p *Props) error {
		if trimmed := strings.TrimSpace(rawURL); trimmed != "" {
			p.Endpoint = strings.TrimRight(trimmed, "/")
		}
		return nil
	}
}

// WithEncryptedCredentials sets the encrypted GCP service-account JSON or bearer-token JSON (enc:v1:...).
func WithEncryptedCredentials(encryptedJSON, source string) Option {
	return func(p *Props) error {
		p.EncryptedCredentials = strings.TrimSpace(encryptedJSON)
		if trimmed := strings.TrimSpace(source); trimmed != "" {
			p.CredentialsSource = trimmed
		}
		return nil
	}
}

// WithEncryptionKey sets the master key used to decrypt EncryptedCredentials.
func WithEncryptionKey(key string) Option {
	return func(p *Props) error {
		p.EncryptionKey = strings.TrimSpace(key)
		return nil
	}
}

// WithSeedConfigPath sets the JSON file used to seed an empty Firestore database.
func WithSeedConfigPath(path string) Option {
	return func(p *Props) error {
		p.SeedConfigPath = strings.TrimSpace(path)
		return nil
	}
}

// WithTimeout configures the HTTP request timeout for Firestore REST API calls.
func WithTimeout(d time.Duration) Option {
	return func(p *Props) error {
		p.Timeout = d
		return nil
	}
}

// WithHTTPClient injects a custom *http.Client (useful for custom transports or tests).
func WithHTTPClient(client *http.Client) Option {
	return func(p *Props) error {
		p.HTTPClient = client
		return nil
	}
}

// Validate checks all Google Cloud Firestore properties, including strict encrypted-credentials
// validation, without making any network requests.
func (p *Props) Validate() error {
	errs := store.NewValidationErrors(Driver)
	p.resolvedCreds = parsedCredentials{}

	if p.Endpoint == "" {
		p.Endpoint = DefaultEndpoint
	}
	isLoopback, endpointErr := validateEndpointURL(p.Endpoint)
	if endpointErr != nil {
		errs.Add("endpoint", endpointErr.Error())
	}

	if p.ProjectID == "" {
		errs.Add("projectId", "requires storage.firestore.projectId or FIRESTORE_PROJECT_ID")
	} else if isLoopback {
		if !reEmulatorProjectID.MatchString(p.ProjectID) {
			errs.Addf("projectId", "invalid project ID %q", p.ProjectID)
		}
	} else if !reGCPProjectID.MatchString(p.ProjectID) {
		errs.Addf("projectId", "must be a valid GCP project ID (4-30 lowercase letters, digits, or hyphens starting with a letter), got %q", p.ProjectID)
	}

	if p.DatabaseID == "" {
		p.DatabaseID = DefaultDatabaseID
	}
	if strings.ContainsAny(p.DatabaseID, "/ \t\r\n") {
		errs.Addf("databaseId", "invalid database ID %q (must not contain slashes or whitespace)", p.DatabaseID)
	}

	if p.CollectionPrefix != "" && !reCollectionPrefix.MatchString(p.CollectionPrefix) {
		errs.Addf("collectionPrefix", "must match [a-zA-Z0-9_-]{1,32}, got %q", p.CollectionPrefix)
	}

	sourceLabel := p.CredentialsSource
	if sourceLabel == "" {
		sourceLabel = "credentials"
	}

	if p.EncryptedCredentials != "" {
		if !secretbox.IsEncrypted(p.EncryptedCredentials) {
			errs.Addf("credentials", "%s must be encrypted (%s...); run 'SECRET_ENCRYPTION_KEY=<key> go run ./cmd/server secret encrypt'", sourceLabel, secretbox.Prefix)
		} else if p.EncryptionKey == "" {
			errs.Addf("encryptionKey", "SECRET_ENCRYPTION_KEY is required to decrypt %s", sourceLabel)
		} else {
			plainJSON, err := secretbox.Decrypt(p.EncryptedCredentials, p.EncryptionKey)
			if err != nil {
				errs.Addf("credentials", "decrypt %s: %v", sourceLabel, err)
			} else {
				creds, parseErr := parseCredentialsJSON([]byte(plainJSON))
				if parseErr != nil {
					errs.Addf("credentials", "%s: %v", sourceLabel, parseErr)
				} else {
					p.resolvedCreds = creds
				}
			}
		}
	} else if isLoopback {
		p.resolvedCreds = parsedCredentials{Mode: "emulator"}
	} else if endpointErr == nil {
		errs.Addf("credentials", "remote Firestore requires encrypted credentials (%s...) via FIRESTORE_CREDENTIALS or storage.firestore.credentialsEncrypted", secretbox.Prefix)
	}

	if p.Timeout <= 0 {
		errs.Add("timeout", "must be > 0")
	}

	return errs.Err()
}

// Validate applies functional options and validates Firestore properties without making network calls.
func Validate(opts ...Option) error {
	_, err := store.ApplyOptions(DefaultProps(), opts...)
	return err
}

func validateEndpointURL(raw string) (bool, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return false, fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false, errors.New("URL must include a host")
	}
	if u.User != nil {
		return false, errors.New("must not embed credentials in URL")
	}
	q := u.Query()
	for _, forbidden := range []string{"key", "api_key", "token", "authToken", "auth_token", "access_token", "jwt"} {
		if q.Has(forbidden) {
			return false, fmt.Errorf("must not embed secret query parameter %q in endpoint URL", forbidden)
		}
	}
	isLoopback := isLoopbackHost(host)
	switch scheme {
	case "https":
		return isLoopback, nil
	case "http":
		if !isLoopback {
			return false, fmt.Errorf("insecure http:// endpoint is only permitted for localhost/loopback Firestore emulator; use https://")
		}
		return true, nil
	default:
		return false, fmt.Errorf("unsupported URL scheme %q (expected https:// or loopback http://)", u.Scheme)
	}
}

func parseCredentialsJSON(raw []byte) (parsedCredentials, error) {
	var payload struct {
		Type        string `json:"type"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
		AccessToken string `json:"accessToken"`
		SnakeToken  string `json:"access_token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return parsedCredentials{}, fmt.Errorf("invalid credentials JSON: %w", err)
	}

	if tok := strings.TrimSpace(payload.AccessToken); tok != "" {
		return parsedCredentials{AccessToken: tok, Mode: "bearer_token"}, nil
	}
	if tok := strings.TrimSpace(payload.SnakeToken); tok != "" {
		return parsedCredentials{AccessToken: tok, Mode: "bearer_token"}, nil
	}

	email := strings.TrimSpace(payload.ClientEmail)
	if email == "" || !strings.Contains(email, "@") {
		return parsedCredentials{}, errors.New("service account JSON requires a valid client_email (or accessToken)")
	}
	keyPEM := strings.TrimSpace(payload.PrivateKey)
	if keyPEM == "" {
		return parsedCredentials{}, errors.New("service account JSON requires private_key")
	}
	privKey, err := parseRSAPrivateKey(keyPEM)
	if err != nil {
		return parsedCredentials{}, fmt.Errorf("invalid service account private_key: %w", err)
	}

	tokenURI := strings.TrimSpace(payload.TokenURI)
	if tokenURI == "" {
		tokenURI = DefaultTokenURI
	}
	if _, err := validateEndpointURL(tokenURI); err != nil {
		return parsedCredentials{}, fmt.Errorf("invalid service account token_uri: %w", err)
	}

	return parsedCredentials{
		ClientEmail: email,
		PrivateKey:  privKey,
		TokenURI:    tokenURI,
		Mode:        "service_account",
	}, nil
}

func parseRSAPrivateKey(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, errors.New("not a valid PEM block")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("private key is not RSA")
		}
		return rsaKey, nil
	}
	if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rsaKey, nil
	}
	return nil, errors.New("unsupported RSA private key encoding")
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
