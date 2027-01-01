package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"boat-tourism/internal/cache"
	"boat-tourism/internal/config"
	"boat-tourism/internal/model"
	"boat-tourism/internal/notifications"
	"boat-tourism/internal/notifications/email"
	"boat-tourism/internal/notifications/whatsapp"
	"boat-tourism/internal/secretbox"
	"boat-tourism/internal/server"
	"boat-tourism/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "secret" {
		if err := runSecretCLI(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	rootDir, err := os.Getwd()
	if err != nil {
		log.Fatalf("resolve working directory: %v", err)
	}

	serviceCfg, err := config.Load(rootDir)
	if err != nil {
		log.Fatalf("load service config: %v", err)
	}

	dbPath := filepath.Join(serviceCfg.Storage.DataDir, "boat-tourism.sqlite")
	uploadsDir := filepath.Join(serviceCfg.Storage.DataDir, "uploads")
	seedConfig := serviceCfg.Fallback.File
	if strings.TrimSpace(seedConfig) == "" {
		seedConfig = filepath.Join(rootDir, "site-config.json")
	}

	var (
		repo          cache.BackingStore
		adminUser     string
		generatedPass string
		degraded      bool
	)

	st, err := store.OpenWithOptions(store.Options{
		Driver:         serviceCfg.Storage.Driver,
		DBPath:         dbPath,
		DatabaseURL:    serviceCfg.Storage.DatabaseURL,
		AuthToken:      serviceCfg.Storage.AuthToken,
		SeedConfigPath: seedConfig,
	})
	if err != nil {
		if !serviceCfg.Fallback.Enabled {
			log.Fatalf("open sqlite store: %v", err)
		}
		degraded = true
		log.Printf("WARN: open sqlite store failed (%v); starting in degraded fallback mode using %s", err, serviceCfg.Fallback.File)
	} else {
		defer st.Close()
		adminUser, generatedPass, err = st.EnsureAdminUser(
			serviceCfg.AdminUsername,
			serviceCfg.AdminPassword,
			serviceCfg.IsProduction,
		)
		if err != nil {
			log.Fatalf("initialize admin user: %v", err)
		}
		repo = cache.WrapStore(st, cache.Config{
			Enabled:    serviceCfg.Cache.Enabled,
			TTL:        serviceCfg.Cache.TTL,
			MaxEntries: serviceCfg.Cache.MaxEntries,
		})
	}

	repo, err = cache.WrapWithFallback(repo, cache.FallbackConfig{
		Enabled: serviceCfg.Fallback.Enabled,
		File:    serviceCfg.Fallback.File,
	})
	if err != nil {
		log.Fatalf("initialize default json fallback: %v", err)
	}

	emailChannel := email.NewNotifier(email.Config{
		Enabled:           serviceCfg.Email.Enabled,
		Provider:          serviceCfg.Email.Provider,
		From:              serviceCfg.Email.From,
		To:                serviceCfg.Email.To,
		NotifyCustomer:    serviceCfg.Email.NotifyCustomer,
		Timeout:           serviceCfg.Email.Timeout,
		APIKey:            serviceCfg.Email.APIKey,
		GmailClientID:     serviceCfg.Email.GmailClientID,
		GmailClientSecret: serviceCfg.Email.GmailClientSecret,
		GmailRefreshToken: serviceCfg.Email.GmailRefreshToken,
	})

	whatsappChannel := whatsapp.NewNotifier(whatsapp.Config{
		Enabled:           serviceCfg.WhatsApp.Enabled,
		Provider:          serviceCfg.WhatsApp.Provider,
		To:                serviceCfg.WhatsApp.To,
		NotifyCustomer:    serviceCfg.WhatsApp.NotifyCustomer,
		Timeout:           serviceCfg.WhatsApp.Timeout,
		MetaAPIVersion:    serviceCfg.WhatsApp.MetaAPIVersion,
		TemplateLanguage:  serviceCfg.WhatsApp.TemplateLanguage,
		CustomerTemplate:  serviceCfg.WhatsApp.CustomerTemplate,
		MetaAccessToken:   serviceCfg.WhatsApp.MetaAccessToken,
		MetaPhoneNumberID: serviceCfg.WhatsApp.MetaPhoneNumberID,
		TwilioAccountSID:  serviceCfg.WhatsApp.TwilioAccountSID,
		TwilioAuthToken:   serviceCfg.WhatsApp.TwilioAuthToken,
		TwilioFrom:        serviceCfg.WhatsApp.TwilioFrom,
	})

	// Register all notification targets through the common notifications.Channel interface.
	dispatcher := notifications.NewDispatcher(emailChannel, whatsappChannel)

	srv, err := server.New(server.Config{
		RootDir:       rootDir,
		UploadsDir:    uploadsDir,
		Store:         repo,
		Notifications: dispatcher,
	})
	if err != nil {
		log.Fatalf("create server: %v", err)
	}

	addr := fmt.Sprintf("%s:%s", serviceCfg.Server.Host, serviceCfg.Server.Port)

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
		_ = dispatcher.Close(ctx)
	}()

	displayHost := serviceCfg.Server.Host
	if displayHost == "0.0.0.0" {
		displayHost = "localhost"
	}
	log.Printf("Boat tourism website: http://%s:%s", displayHost, serviceCfg.Server.Port)
	if !degraded {
		log.Printf("Admin dashboard:      http://%s:%s/admin (username: %s)", displayHost, serviceCfg.Server.Port, adminUser)
		if serviceCfg.Storage.IsRemote() {
			tokenStatus := "none"
			if serviceCfg.Storage.AuthTokenSource != "" {
				tokenStatus = fmt.Sprintf("encrypted via %s", serviceCfg.Storage.AuthTokenSource)
			}
			log.Printf("SQLite database:      remote Turso (%s, token: %s)", secretbox.RedactURL(serviceCfg.Storage.DatabaseURL), tokenStatus)
		} else {
			log.Printf("SQLite database:      local (%s)", dbPath)
		}
	} else {
		log.Printf("SQLite database:      UNAVAILABLE (degraded read-only fallback mode)")
	}
	if serviceCfg.Cache.Enabled && !degraded {
		log.Printf("Backend cache:        enabled (ttl: %s, maxEntries: %d)", serviceCfg.Cache.TTL, serviceCfg.Cache.MaxEntries)
	} else {
		log.Printf("Backend cache:        disabled")
	}
	if serviceCfg.Fallback.Enabled {
		log.Printf("Default JSON fallback: enabled (%s)", serviceCfg.Fallback.File)
	} else {
		log.Printf("Default JSON fallback: disabled")
	}
	var currentBiz model.Business
	if settings, bizErr := repo.GetSettings(); bizErr == nil && settings != nil {
		currentBiz = settings.Business
	}
	for _, ch := range dispatcher.Statuses(currentBiz) {
		if !ch.Enabled {
			log.Printf("Notify [%-8s]:    disabled (provider: %s)", ch.ID, ch.Provider)
		} else if ch.Configured {
			log.Printf("Notify [%-8s]:    enabled (provider: %s, auth: %s, to: %s, notifyCustomer: %v)",
				ch.ID, ch.Provider, ch.AuthMode, strings.Join(ch.Recipients, ", "), ch.NotifyCustomer)
		} else {
			log.Printf("Notify [%-8s]:    enabled but incomplete (provider: %s — %s)", ch.ID, ch.Provider, ch.Reason)
		}
	}
	if generatedPass != "" {
		log.Printf("Initial local admin password (save or change in /admin -> Settings): %s", generatedPass)
	}

	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
	<-shutdownDone
}

func runSecretCLI(args []string) error {
	usage := func() error {
		return errors.New("usage:\n" +
			"  server secret keygen                              Generate a random SECRET_ENCRYPTION_KEY\n" +
			"  SECRET_ENCRYPTION_KEY=... server secret encrypt   Encrypt a secret read from stdin -> enc:v1:...\n" +
			"  SECRET_ENCRYPTION_KEY=... server secret decrypt   Verify/decrypt an enc:v1:... value from stdin")
	}
	if len(args) == 0 {
		return usage()
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "keygen":
		key, err := secretbox.GenerateKey()
		if err != nil {
			return err
		}
		fmt.Println(key)
		return nil

	case "encrypt":
		key := strings.TrimSpace(os.Getenv("SECRET_ENCRYPTION_KEY"))
		if key == "" {
			key = strings.TrimSpace(os.Getenv("TURSO_TOKEN_ENCRYPTION_KEY"))
		}
		if key == "" {
			return errors.New("set SECRET_ENCRYPTION_KEY in the environment (generate one with: server secret keygen)")
		}
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("read stdin: %w", err)
		}
		plain := strings.TrimSpace(string(raw))
		if plain == "" {
			return errors.New("no secret provided on stdin (example: printf '%s' \"$TOKEN\" | SECRET_ENCRYPTION_KEY=... go run ./cmd/server secret encrypt)")
		}
		enc, err := secretbox.Encrypt(plain, key)
		if err != nil {
			return err
		}
		fmt.Println(enc)
		return nil

	case "decrypt":
		key := strings.TrimSpace(os.Getenv("SECRET_ENCRYPTION_KEY"))
		if key == "" {
			key = strings.TrimSpace(os.Getenv("TURSO_TOKEN_ENCRYPTION_KEY"))
		}
		if key == "" {
			return errors.New("set SECRET_ENCRYPTION_KEY in the environment")
		}
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("read stdin: %w", err)
		}
		plain, err := secretbox.Decrypt(strings.TrimSpace(string(raw)), key)
		if err != nil {
			return err
		}
		fmt.Println(plain)
		return nil

	default:
		return usage()
	}
}
