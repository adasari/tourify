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
)

const (
	DefaultServiceConfigFile = "service-config.json"
	DefaultPort              = "4173"
	DefaultDataDir           = "data"
	DefaultCacheEnabled      = true
	DefaultCacheTTL          = 10 * time.Minute
	DefaultCacheMaxEntries   = 512
	DefaultFallbackEnabled     = true
	DefaultFallbackFile        = "site-config.json"
	DefaultEmailEnabled              = false
	DefaultEmailProvider             = "brevo"
	DefaultEmailNotifyCustomer       = true
	DefaultEmailTimeout              = 15 * time.Second
	DefaultWhatsAppEnabled           = false
	DefaultWhatsAppProvider          = "meta"
	DefaultWhatsAppNotifyCustomer    = true
	DefaultWhatsAppTimeout           = 15 * time.Second
	DefaultWhatsAppMetaAPIVersion    = "v21.0"
	DefaultWhatsAppTemplateLanguage  = "en"
)

const (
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

type StorageConfig struct {
	DataDir string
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
	DataDir string `json:"dataDir"`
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
	return ServiceConfig{
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: DefaultPort,
		},
		Storage: StorageConfig{
			DataDir: filepath.Join(rootDir, DefaultDataDir),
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
			if d := strings.TrimSpace(fc.Storage.DataDir); d != "" {
				cfg.Storage.DataDir = resolvePath(rootDir, d)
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
		cfg.Storage.DataDir = resolvePath(rootDir, envDataDir)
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
