package cache

import (
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"boat-tourism/internal/model"
)

type toggleableFailureStore struct {
	*countingStore
	fail atomic.Bool
}

var errSimulatedDB = errors.New("simulated sqlite failure")

func (s *toggleableFailureStore) GetPublicSiteConfig() (*model.SiteConfig, error) {
	if s.fail.Load() {
		s.inc("GetPublicSiteConfig")
		return nil, errSimulatedDB
	}
	return s.countingStore.GetPublicSiteConfig()
}

func (s *toggleableFailureStore) GetSettings() (*model.SiteSettings, error) {
	if s.fail.Load() {
		s.inc("GetSettings")
		return nil, errSimulatedDB
	}
	return s.countingStore.GetSettings()
}

func (s *toggleableFailureStore) ListPhotos() ([]model.Photo, error) {
	if s.fail.Load() {
		s.inc("ListPhotos")
		return nil, errSimulatedDB
	}
	return s.countingStore.ListPhotos()
}

func (s *toggleableFailureStore) ListPackages(activeOnly bool) ([]model.Package, error) {
	if s.fail.Load() {
		s.inc("ListPackages")
		return nil, errSimulatedDB
	}
	return s.countingStore.ListPackages(activeOnly)
}

func (s *toggleableFailureStore) ListTestimonials(activeOnly bool) ([]model.Testimonial, error) {
	if s.fail.Load() {
		s.inc("ListTestimonials")
		return nil, errSimulatedDB
	}
	return s.countingStore.ListTestimonials(activeOnly)
}

func (s *toggleableFailureStore) CreateBooking(in model.BookingInput) (*model.Booking, error) {
	if s.fail.Load() {
		return nil, errSimulatedDB
	}
	return s.countingStore.CreateBooking(in)
}

func TestLoadDefaultSiteConfigFromRepoJSON(t *testing.T) {
	path := filepath.Join("..", "..", "site-config.json")
	cfg, err := LoadDefaultSiteConfig(path)
	if err != nil {
		t.Fatalf("LoadDefaultSiteConfig: %v", err)
	}
	if cfg.Version != 1 {
		t.Fatalf("expected version 1, got %d", cfg.Version)
	}
	if cfg.Business.Name == "" || cfg.Labels.NavPackages == "" {
		t.Fatalf("expected populated business and default labels: %+v %+v", cfg.Business, cfg.Labels)
	}
	if len(cfg.Photos) == 0 || len(cfg.Packages) == 0 || len(cfg.Testimonials) == 0 {
		t.Fatalf("expected photos, packages, and testimonials in default JSON")
	}
	for _, p := range cfg.Packages {
		if !p.Active {
			t.Fatalf("expected package %q to default to active=true", p.ID)
		}
	}
}

func TestFallbackOrderCacheThenDBThenDefaultJSONAndInstantRecovery(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	db := &toggleableFailureStore{countingStore: newCountingStore()}
	db.business.Name = "Live DB Boat Tours"

	mem := NewMemoryWithClock(10*time.Minute, 64, func() time.Time { return now })
	cached := NewCachedStore(db, mem, 10*time.Minute)

	jsonPath := filepath.Join("..", "..", "site-config.json")
	expectedDefault, err := LoadDefaultSiteConfig(jsonPath)
	if err != nil {
		t.Fatalf("LoadDefaultSiteConfig: %v", err)
	}
	wrapped, err := WrapWithFallback(cached, FallbackConfig{Enabled: true, File: jsonPath})
	if err != nil {
		t.Fatalf("WrapWithFallback: %v", err)
	}
	fb := wrapped.(*FallbackStore)

	// 1. DB down while cache is EMPTY -> returns default JSON without caching the fallback
	db.fail.Store(true)
	cfg, err := wrapped.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("expected JSON fallback on empty cache + DB failure, got err: %v", err)
	}
	if cfg.Business.Name != expectedDefault.Business.Name || len(cfg.Packages) == 0 || len(cfg.Testimonials) == 0 {
		t.Fatalf("unexpected fallback site config: %+v", cfg.Business)
	}
	if fb.FallbackHits() != 1 || mem.Stats().Entries != 0 {
		t.Fatalf("fallback must NOT poison cache: fallbacks=%d cacheEntries=%d", fb.FallbackHits(), mem.Stats().Entries)
	}

	// Mutating fallback response must not mutate internal default snapshot
	cfg.Business.Name = "MUTATED"
	cfg.Packages[0].Highlights[0] = "MUTATED"
	cfgAgain, _ := wrapped.GetPublicSiteConfig()
	if cfgAgain.Business.Name != expectedDefault.Business.Name || cfgAgain.Packages[0].Highlights[0] == "MUTATED" {
		t.Fatalf("caller mutation polluted fallback snapshot")
	}

	// 2. DB recovers -> very next read hits DB immediately (cache was not poisoned) and caches live DB value
	db.fail.Store(false)
	liveCfg, err := wrapped.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig after recovery: %v", err)
	}
	if liveCfg.Business.Name != "Live DB Boat Tours" {
		t.Fatalf("expected immediate recovery to DB value, got %q", liveCfg.Business.Name)
	}

	// 3. DB fails again while cache is WARM -> returns cached DB data (NOT fallback!)
	db.fail.Store(true)
	cachedCfg, err := wrapped.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("expected cached DB value while cache warm, got err: %v", err)
	}
	if cachedCfg.Business.Name != "Live DB Boat Tours" {
		t.Fatalf("expected warm cache to take priority over JSON fallback, got %q", cachedCfg.Business.Name)
	}

	// 4. Cache expires after 10m TTL while DB is still down -> falls back to default JSON again
	now = now.Add(10 * time.Minute)
	expiredCfg, err := wrapped.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("expected fallback after cache TTL expiry + DB failure: %v", err)
	}
	if expiredCfg.Business.Name != expectedDefault.Business.Name {
		t.Fatalf("expected default JSON name after cache expiry, got %q", expiredCfg.Business.Name)
	}

	// 5. Writes/bookings NEVER fabricate fallback data; they propagate DB errors
	if _, err := wrapped.CreateBooking(model.BookingInput{CustomerName: "Test"}); !errors.Is(err, errSimulatedDB) {
		t.Fatalf("expected DB error on CreateBooking during outage, got %v", err)
	}
}

func TestFallbackDisabledAndNilStoreDegradedMode(t *testing.T) {
	db := &toggleableFailureStore{countingStore: newCountingStore()}
	db.fail.Store(true)

	// Disabled fallback propagates DB error directly
	unwrapped, err := WrapWithFallback(db, FallbackConfig{Enabled: false, File: "ignored.json"})
	if err != nil {
		t.Fatalf("WrapWithFallback disabled: %v", err)
	}
	if _, err := unwrapped.GetPublicSiteConfig(); !errors.Is(err, errSimulatedDB) {
		t.Fatalf("expected DB error when fallback disabled, got %v", err)
	}

	// Degraded startup mode (next == nil): public reads serve default JSON, writes/auth return ErrStoreUnavailable
	jsonPath := filepath.Join("..", "..", "site-config.json")
	expectedDefault, err := LoadDefaultSiteConfig(jsonPath)
	if err != nil {
		t.Fatalf("LoadDefaultSiteConfig: %v", err)
	}
	degraded, err := WrapWithFallback(nil, FallbackConfig{Enabled: true, File: jsonPath})
	if err != nil {
		t.Fatalf("WrapWithFallback nil store: %v", err)
	}
	cfg, err := degraded.GetPublicSiteConfig()
	if err != nil || cfg.Business.Name != expectedDefault.Business.Name {
		t.Fatalf("expected default JSON in degraded mode, got %+v err=%v", cfg, err)
	}
	photos, err := degraded.ListPhotos()
	if err != nil || len(photos) == 0 {
		t.Fatalf("expected default photos in degraded mode")
	}
	pkgs, err := degraded.ListPackages(true)
	if err != nil || len(pkgs) == 0 {
		t.Fatalf("expected default active packages in degraded mode")
	}
	reviews, err := degraded.ListTestimonials(true)
	if err != nil || len(reviews) == 0 {
		t.Fatalf("expected default active testimonials in degraded mode")
	}
	if _, err := degraded.CreateBooking(model.BookingInput{CustomerName: "Test"}); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("expected ErrStoreUnavailable on degraded CreateBooking, got %v", err)
	}
	if _, err := degraded.UpdateSettings(model.SettingsPayload{Business: model.Business{Name: "Test"}}); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("expected ErrStoreUnavailable on degraded UpdateSettings, got %v", err)
	}
}
