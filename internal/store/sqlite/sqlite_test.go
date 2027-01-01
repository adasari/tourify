package sqlite

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"boat-tourism/internal/auth"
	"boat-tourism/internal/model"
	"boat-tourism/internal/store"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	seedPath := filepath.Join("..", "..", "..", "site-config.json")
	st, err := New(WithDBPath(dbPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("sqlite.New: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestValidateProps(t *testing.T) {
	dir := t.TempDir()
	if err := Validate(WithDataDir(dir)); err != nil {
		t.Fatalf("expected valid DataDir props, got %v", err)
	}
	if err := Validate(WithDBPath(filepath.Join(dir, "custom.sqlite")), WithJournalMode("wal"), WithBusyTimeout(3*time.Second), WithMaxOpenConns(1)); err != nil {
		t.Fatalf("expected valid DBPath props, got %v", err)
	}

	cases := []struct {
		name string
		opts []Option
		want string
	}{
		{name: "missing path and dir", opts: nil, want: "dbPath"},
		{name: "remote url as dbPath", opts: []Option{WithDBPath("libsql://example.turso.io")}, want: "local file path"},
		{name: "bad fileName with slash", opts: []Option{WithDataDir(dir), WithFileName("sub/db.sqlite")}, want: "fileName"},
		{name: "bad journalMode", opts: []Option{WithDataDir(dir), WithJournalMode("BOGUS")}, want: "journalMode"},
		{name: "negative busyTimeout", opts: []Option{WithDataDir(dir), WithBusyTimeout(-1 * time.Second)}, want: "busyTimeout"},
		{name: "zero maxOpenConns", opts: []Option{WithDataDir(dir), WithMaxOpenConns(0)}, want: "maxOpenConns"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.opts...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate(%s): got %v, want substring %q", tc.name, err, tc.want)
			}
		})
	}
}

func TestSeedAndSiteConfig(t *testing.T) {
	st := openTestStore(t)
	if info := st.Info(); info.Driver != store.DriverSQLite || info.Remote {
		t.Fatalf("unexpected Info: %+v", info)
	}
	cfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig: %v", err)
	}
	if cfg.Business.Name == "" || len(cfg.Photos) == 0 || len(cfg.Packages) == 0 {
		t.Fatalf("expected seeded config, got: %+v", cfg)
	}
}

func TestAdminAuthServiceOverSQLiteStore(t *testing.T) {
	st := openTestStore(t)
	authSvc := auth.NewService(st)
	finalUser, _, err := authSvc.EnsureAdminUser("admin", "InitialPass123!", false)
	if err != nil || finalUser != "admin" {
		t.Fatalf("EnsureAdminUser finalUser=%q err=%v", finalUser, err)
	}
	user, err := authSvc.AuthenticateAdmin("admin", "InitialPass123!")
	if err != nil || user == nil {
		t.Fatalf("AuthenticateAdmin failed: %v", err)
	}
	if bad, _ := authSvc.AuthenticateAdmin("admin", "wrong"); bad != nil {
		t.Fatalf("expected wrong password to fail")
	}

	s1, err := authSvc.CreateSession(user.ID)
	if err != nil {
		t.Fatalf("CreateSession s1: %v", err)
	}
	s2, err := authSvc.CreateSession(user.ID)
	if err != nil {
		t.Fatalf("CreateSession s2: %v", err)
	}
	if err := authSvc.ChangeAdminPassword(user.ID, "InitialPass123!", "UpdatedPass456!"); err != nil {
		t.Fatalf("ChangeAdminPassword: %v", err)
	}
	if err := authSvc.DeleteOtherSessions(user.ID, s1); err != nil {
		t.Fatalf("DeleteOtherSessions: %v", err)
	}
	if u, _ := authSvc.GetSessionUser(s1); u == nil {
		t.Fatalf("current session should remain valid after DeleteOtherSessions")
	}
	if u, _ := authSvc.GetSessionUser(s2); u != nil {
		t.Fatalf("other sessions should be revoked after DeleteOtherSessions")
	}
}

func TestBookingsRangeFilteringAndStats(t *testing.T) {
	st := openTestStore(t)
	cfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig: %v", err)
	}
	pkgID := cfg.Packages[0].ID

	recent, err := st.CreateBooking(model.BookingInput{
		CustomerName:  "Ananya Rao",
		CustomerPhone: "+91 98765 43210",
		CustomerEmail: "ananya@example.com",
		PackageID:     pkgID,
		TravelDate:    "2026-08-15",
		Guests:        4,
		Notes:         "Morning slot",
	})
	if err != nil {
		t.Fatalf("CreateBooking recent: %v", err)
	}

	older, err := st.CreateBooking(model.BookingInput{
		CustomerName:  "Kiran Kumar",
		CustomerPhone: "+91 91234 56789",
		PackageID:     pkgID,
		TravelDate:    "2026-01-10",
		Guests:        2,
	})
	if err != nil {
		t.Fatalf("CreateBooking older: %v", err)
	}
	oldStamp := time.Now().UTC().AddDate(0, 0, -45).Format(time.RFC3339)
	if _, err := st.DB().Exec(`UPDATE bookings SET created_at = ? WHERE id = ?`, oldStamp, older.ID); err != nil {
		t.Fatalf("backdate booking: %v", err)
	}

	last30, err := st.ListBookings("30d", "")
	if err != nil {
		t.Fatalf("ListBookings 30d: %v", err)
	}
	if len(last30) != 1 || last30[0].ID != recent.ID {
		t.Fatalf("expected 1 recent booking in 30d range, got %d", len(last30))
	}

	all, err := st.ListBookings("all", "")
	if err != nil {
		t.Fatalf("ListBookings all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 total bookings, got %d", len(all))
	}

	updated, err := st.UpdateBookingStatus(recent.ID, "confirmed")
	if err != nil || updated.Status != "confirmed" {
		t.Fatalf("UpdateBookingStatus: %+v %v", updated, err)
	}

	stats, err := st.GetDashboardStats()
	if err != nil {
		t.Fatalf("GetDashboardStats: %v", err)
	}
	if stats.Last30DaysBookings != 1 || stats.TotalBookings != 2 || stats.TotalCustomers != 2 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	if err := st.DeleteBooking(older.ID, "owner"); err != nil {
		t.Fatalf("DeleteBooking: %v", err)
	}
	if err := st.DeleteBooking(older.ID, "owner"); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting already soft-deleted booking, got %v", err)
	}
	if _, err := st.GetBookingByID(older.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound fetching soft-deleted booking, got %v", err)
	}
	afterDelAll, err := st.ListBookings("all", "")
	if err != nil || len(afterDelAll) != 1 || afterDelAll[0].ID != recent.ID {
		t.Fatalf("expected soft-deleted booking excluded from ListBookings, got %+v err=%v", afterDelAll, err)
	}
	afterDelStats, err := st.GetDashboardStats()
	if err != nil || afterDelStats.TotalBookings != 1 || afterDelStats.TotalCustomers != 1 {
		t.Fatalf("expected soft-deleted booking excluded from dashboard stats, got %+v err=%v", afterDelStats, err)
	}
	var dbName, dbDeletedAt, dbDeletedBy string
	if err := st.DB().QueryRow(`SELECT customer_name, deleted_at, deleted_by FROM bookings WHERE id = ?`, older.ID).Scan(&dbName, &dbDeletedAt, &dbDeletedBy); err != nil {
		t.Fatalf("expected soft-deleted booking row preserved in DB: %v", err)
	}
	if dbName != "Kiran Kumar" || dbDeletedAt == "" || dbDeletedBy != "owner" {
		t.Fatalf("unexpected soft-deleted booking DB columns: name=%q deleted_at=%q deleted_by=%q", dbName, dbDeletedAt, dbDeletedBy)
	}
}

func TestPackageAndPhotoConstraints(t *testing.T) {
	st := openTestStore(t)
	seedPath := filepath.Join("..", "..", "..", "site-config.json")
	photos, err := st.ListPhotos()
	if err != nil || len(photos) == 0 {
		t.Fatalf("ListPhotos: %v", err)
	}

	if _, err := st.DeletePhoto(photos[0].ID); err == nil {
		t.Fatalf("expected error deleting photo referenced by package")
	}

	created, err := st.UpsertPackage("", model.Package{
		Name:        "Private Night Boat",
		PackageType: "private-charter",
		Persons:     6,
		Duration:    "3 Hours",
		ImageID:     photos[0].ID,
		ImageURL:    "https://images.example.com/boat-night.jpg",
		Pricing:     []model.PriceTier{{Label: "Boat", Price: "₹4,000"}},
		Highlights:  []string{"Private vessel with crew", "Lantern-lit dinner on board"},
		Active:      false,
	})
	if err != nil {
		t.Fatalf("UpsertPackage: %v", err)
	}
	if created.PackageType != "private-charter" || created.Persons != 6 || created.ImageURL != "https://images.example.com/boat-night.jpg" {
		t.Fatalf("new package fields did not persist: %+v", created)
	}

	for _, bad := range []model.Package{
		{Name: "Bad URL", Duration: "1 day", ImageID: photos[0].ID, ImageURL: "javascript:alert(1)", Active: true},
		{Name: "HTTP URL", Duration: "1 day", ImageID: photos[0].ID, ImageURL: "http://example.com/a.jpg", Active: true},
		{Name: "Bad Type", Duration: "1 day", PackageType: "submarine", ImageID: photos[0].ID, Active: true},
		{Name: "Too Many", Duration: "1 day", Persons: 99, ImageID: photos[0].ID, Active: true},
	} {
		if _, err := st.UpsertPackage("", bad); err == nil {
			t.Fatalf("expected validation error for package %+v", bad)
		}
	}

	legacyPath := filepath.Join(t.TempDir(), "legacy.db")
	legacyStore, err := New(WithDBPath(legacyPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("Open legacy seed: %v", err)
	}
	if _, err := legacyStore.DB().Exec(`
		CREATE TABLE packages_old (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			duration TEXT NOT NULL,
			timing TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT '',
			pricing_json TEXT NOT NULL DEFAULT '[]',
			highlights_json TEXT NOT NULL DEFAULT '[]',
			image_id TEXT NOT NULL REFERENCES photos(id) ON DELETE RESTRICT,
			active INTEGER NOT NULL DEFAULT 1,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
		INSERT INTO packages_old SELECT id, name, duration, timing, summary, pricing_json, highlights_json, image_id, active, sort_order, created_at, updated_at FROM packages;
		DROP TABLE packages;
		ALTER TABLE packages_old RENAME TO packages;
	`); err != nil {
		t.Fatalf("simulate legacy schema: %v", err)
	}
	_ = legacyStore.Close()
	migrated, err := New(WithDBPath(legacyPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("reopen legacy db for auto-migration: %v", err)
	}
	defer migrated.Close()
	migratedPkgs, err := migrated.ListPackages(false)
	if err != nil || len(migratedPkgs) == 0 || migratedPkgs[0].PackageType != "sightseeing" || migratedPkgs[0].Persons != 1 {
		t.Fatalf("expected migrated legacy packages with defaults, got %+v err=%v", migratedPkgs, err)
	}

	pubCfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig: %v", err)
	}
	for _, p := range pubCfg.Packages {
		if p.ID == created.ID {
			t.Fatalf("inactive package should not appear in public site config")
		}
	}

	pubCfg.Business.Phone = "+91 98765 43210"
	pubCfg.Business.SecondaryPhone = "+91 91234 56789"
	demoFalse := false
	if _, err := st.UpdateSettings(model.SettingsPayload{Demo: &demoFalse, Business: pubCfg.Business}); err != nil {
		t.Fatalf("UpdateSettings without labels: %v", err)
	}
	customLabels := model.DefaultSiteLabels()
	customLabels.BrandSubtitle = "GODAVARI RIVER CRUISES"
	customLabels.NavPackages = "Boat Trips"
	customLabels.HeaderCta = "Reserve Now"
	customLabels.PackagesTitle = "Explore our river packages."
	customLabels.HeroNote = ""
	if savedSettings, err := st.UpdateSettings(model.SettingsPayload{
		Demo:     &demoFalse,
		Business: pubCfg.Business,
		Labels:   &customLabels,
	}); err != nil {
		t.Fatalf("UpdateSettings with labels: %v", err)
	} else if savedSettings.Labels.NavPackages != "Boat Trips" || savedSettings.Labels.HeaderCta != "Reserve Now" || savedSettings.Labels.HeroNote != "" {
		t.Fatalf("unexpected saved labels: %+v", savedSettings.Labels)
	}
	badLabels := model.DefaultSiteLabels()
	badLabels.NavHome = "   "
	if _, err := st.UpdateSettings(model.SettingsPayload{Business: pubCfg.Business, Labels: &badLabels}); err == nil {
		t.Fatalf("expected error for blank required menu label")
	}
	reloaded, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig after settings update: %v", err)
	}
	if reloaded.Labels.BrandSubtitle != "GODAVARI RIVER CRUISES" || reloaded.Labels.PackagesTitle != "Explore our river packages." || reloaded.Labels.HeroNote != "" {
		t.Fatalf("expected persisted custom labels on public config, got: %+v", reloaded.Labels)
	}
	if reloaded.Demo || reloaded.Business.SecondaryPhone != "+91 91234 56789" {
		t.Fatalf("settings update did not persist: %+v", reloaded)
	}

	customTheme := model.SiteTheme{
		Preset:      "royal-maroon",
		Primary:     "#7a1f3d",
		PrimaryDark: "#4f1227",
		Header:      "#5a152c",
		Background:  "#fcf8f4",
		ButtonBg:    "#f6e6c8",
		Accent:      "#f2d2db",
		Ink:         "#2a141b",
	}
	customFeatures := model.SiteFeatures{
		ShowPricesInPackages: true,
		ShowPricesInBooking:  false,
		PriceHiddenText:      "Custom floral quote on request",
		BookingDateLabel:     "Event date",
		BookingGuestsLabel:   "Expected guests",
		BookingMaxGuests:     500,
		BookingNotesHint:     "Tell us your theme & colors",
		BookingSubmitLabel:   "Request consultation",
		BookingVenueEnabled:  true,
		BookingVenueLabel:    "Event venue",
		PackageCategories: []model.PackageCategory{
			{Value: "wedding-decor", Label: "Wedding Decor"},
			{Value: "birthday", Label: "Birthday & Milestones"},
		},
	}
	customSections := []model.SiteSection{
		{ID: "home", Type: "hero", Enabled: true, ShowInNav: true, NavLabel: "Welcome"},
		{ID: "packages", Type: "packages", Enabled: true, ShowInNav: true, NavLabel: "Collections"},
		{ID: "booking", Type: "booking", Enabled: true, ShowInNav: true, NavLabel: "Enquire"},
		{ID: "gallery", Type: "gallery", Enabled: false, ShowInNav: false, NavLabel: "Portfolio"},
		{ID: "contact", Type: "contact", Enabled: true, ShowInNav: true, NavLabel: "Contact"},
	}
	pubCfg.Business.LogoIcon = "sparkles"
	pubCfg.Business.ServiceNoun = "events & decorations"
	if savedCustom, err := st.UpdateSettings(model.SettingsPayload{
		Demo:     &demoFalse,
		Business: pubCfg.Business,
		Theme:    &customTheme,
		Features: &customFeatures,
		Sections: &customSections,
	}); err != nil {
		t.Fatalf("UpdateSettings with theme/features/sections: %v", err)
	} else if savedCustom.Theme.Primary != "#7a1f3d" || savedCustom.Features.ShowPricesInBooking || savedCustom.Features.BookingMaxGuests != 500 || savedCustom.Sections[2].Type != "booking" || savedCustom.Business.LogoIcon != "sparkles" {
		t.Fatalf("unexpected saved customization: %+v", savedCustom)
	}
	bigEventBooking, err := st.CreateBooking(model.BookingInput{
		CustomerName:  "Kavya Reddy",
		CustomerPhone: "+91 98480 12345",
		PackageID:     "help",
		TravelDate:    "2026-11-18",
		Guests:        250,
		Notes:         "Venue: Palace Gardens",
	})
	if err != nil || bigEventBooking.Guests != 250 {
		t.Fatalf("expected 250-guest booking to succeed when BookingMaxGuests=500, got %+v err=%v", bigEventBooking, err)
	}

	legacySettingsPath := filepath.Join(t.TempDir(), "legacy-settings.db")
	legacySettingsStore, err := New(WithDBPath(legacySettingsPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("Open legacy settings db: %v", err)
	}
	if _, err := legacySettingsStore.DB().Exec(`
		CREATE TABLE business_settings_old (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			demo INTEGER NOT NULL DEFAULT 1,
			name TEXT NOT NULL,
			village TEXT NOT NULL,
			region TEXT NOT NULL,
			tagline TEXT NOT NULL,
			description TEXT NOT NULL,
			phone TEXT NOT NULL DEFAULT '',
			secondary_phone TEXT NOT NULL DEFAULT '',
			email TEXT NOT NULL DEFAULT '',
			address TEXT NOT NULL,
			hours TEXT NOT NULL,
			map_url TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL
		);
		INSERT INTO business_settings_old SELECT id, demo, name, village, region, tagline, description, phone, secondary_phone, email, address, hours, map_url, updated_at FROM business_settings;
		DROP TABLE business_settings;
		ALTER TABLE business_settings_old RENAME TO business_settings;
	`); err != nil {
		t.Fatalf("simulate legacy business_settings schema: %v", err)
	}
	_ = legacySettingsStore.Close()
	migratedSettings, err := New(WithDBPath(legacySettingsPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("reopen legacy settings db for auto-migration: %v", err)
	}
	defer migratedSettings.Close()
	migratedSiteSettings, err := migratedSettings.GetSettings()
	if err != nil || migratedSiteSettings.Labels.NavHome != "Home" || migratedSiteSettings.Labels.PackagesTitle == "" || migratedSiteSettings.Theme.Primary != "#1d4a3f" || len(migratedSiteSettings.Sections) != 5 {
		t.Fatalf("expected migrated settings with default labels/theme/sections, got %+v err=%v", migratedSiteSettings, err)
	}
}

func TestTestimonialsCRUDReorderAndLegacyMigration(t *testing.T) {
	st := openTestStore(t)
	seedPath := filepath.Join("..", "..", "..", "site-config.json")
	photos, err := st.ListPhotos()
	if err != nil || len(photos) == 0 {
		t.Fatalf("ListPhotos: %v", err)
	}
	seeded, err := st.ListTestimonials(false)
	if err != nil {
		t.Fatalf("ListTestimonials: %v", err)
	}
	if len(seeded) <= len(photos) {
		t.Fatalf("expected more seeded testimonials (%d) than photos (%d)", len(seeded), len(photos))
	}

	created, err := st.UpsertTestimonial("", model.Testimonial{
		Quote:  "Peaceful morning ride through the mist.",
		Author: "Meera N.",
		Meta:   "Sunrise Boat · Vijayawada",
		Rating: 0,
		Active: true,
	})
	if err != nil {
		t.Fatalf("UpsertTestimonial create: %v", err)
	}
	if created.Rating != 0 || !created.Active || created.Author != "Meera N." {
		t.Fatalf("unexpected created testimonial: %+v", created)
	}

	hidden, err := st.UpsertTestimonial(created.ID, model.Testimonial{
		Quote:  created.Quote,
		Author: created.Author,
		Meta:   created.Meta,
		Rating: 4,
		Active: false,
	})
	if err != nil || hidden.Active || hidden.Rating != 4 {
		t.Fatalf("UpsertTestimonial update: %+v err=%v", hidden, err)
	}
	pubCfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig: %v", err)
	}
	for _, item := range pubCfg.Testimonials {
		if item.ID == created.ID {
			t.Fatalf("inactive testimonial should not appear in public site config")
		}
	}

	all, err := st.ListTestimonials(false)
	if err != nil {
		t.Fatalf("ListTestimonials all: %v", err)
	}
	reversedIDs := make([]string, len(all))
	for i := range all {
		reversedIDs[i] = all[len(all)-1-i].ID
	}
	reordered, err := st.ReorderTestimonials(reversedIDs)
	if err != nil || reordered[0].ID != reversedIDs[0] {
		t.Fatalf("ReorderTestimonials failed: %+v err=%v", reordered, err)
	}

	if _, err := st.UpsertTestimonial("", model.Testimonial{Quote: "Great trip", Rating: 6, Active: true}); err == nil {
		t.Fatalf("expected error for rating 6")
	}
	if _, err := st.UpsertTestimonial("", model.Testimonial{Quote: "   ", Rating: 5, Active: true}); err == nil {
		t.Fatalf("expected error for blank quote")
	}
	longQuote := strings.Repeat("a", 181)
	if _, err := st.UpsertTestimonial("", model.Testimonial{Quote: longQuote, Rating: 5, Active: true}); err == nil {
		t.Fatalf("expected error for >180 char quote")
	}

	if err := st.DeleteTestimonial(created.ID); err != nil {
		t.Fatalf("DeleteTestimonial: %v", err)
	}

	legacyPath := filepath.Join(t.TempDir(), "legacy-photo-quotes.db")
	legacyStore, err := New(WithDBPath(legacyPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("Open legacy db: %v", err)
	}
	if _, err := legacyStore.DB().Exec(`
		DELETE FROM testimonials;
		ALTER TABLE photos ADD COLUMN testimonial_quote TEXT NOT NULL DEFAULT '';
		ALTER TABLE photos ADD COLUMN testimonial_author TEXT NOT NULL DEFAULT '';
		ALTER TABLE photos ADD COLUMN testimonial_meta TEXT NOT NULL DEFAULT '';
		ALTER TABLE photos ADD COLUMN testimonial_rating INTEGER NOT NULL DEFAULT 5;
		UPDATE photos SET testimonial_quote = 'Legacy photo quote', testimonial_author = 'Ravi', testimonial_meta = 'Guntur', testimonial_rating = 4 WHERE id = ?;
	`, photos[0].ID); err != nil {
		t.Fatalf("seed legacy photo testimonial columns: %v", err)
	}
	_ = legacyStore.Close()
	migrated, err := New(WithDBPath(legacyPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("reopen legacy db: %v", err)
	}
	defer migrated.Close()
	migratedItems, err := migrated.ListTestimonials(false)
	if err != nil || len(migratedItems) != 1 || migratedItems[0].Quote != "Legacy photo quote" || migratedItems[0].Rating != 4 {
		t.Fatalf("expected migrated legacy testimonial, got %+v err=%v", migratedItems, err)
	}
}

func TestPackageItineraryPersistenceAndMigration(t *testing.T) {
	st := openTestStore(t)
	seedPath := filepath.Join("..", "..", "..", "site-config.json")

	cfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig: %v", err)
	}
	var threeDay *model.Package
	for i := range cfg.Packages {
		if cfg.Packages[i].ID == "papikondalu-lambasingi-3day" {
			threeDay = &cfg.Packages[i]
			break
		}
	}
	if threeDay == nil || len(threeDay.Itinerary) != 3 || threeDay.ReportingPoint == "" || len(threeDay.Exclusions) == 0 {
		t.Fatalf("expected seeded 3-day itinerary package, got: %+v", threeDay)
	}

	photos, err := st.ListPhotos()
	if err != nil || len(photos) == 0 {
		t.Fatalf("ListPhotos: %v", err)
	}

	saved, err := st.UpsertPackage("", model.Package{
		Name:           "Maredumilli & River 2-Day",
		PackageType:    "accommodation",
		Persons:        2,
		Duration:       "2 days · 1 night",
		ImageID:        photos[0].ID,
		ReportingPoint: "Rajahmundry Pushkar Ghat at 7:00 AM",
		ImportantNotes: "Carry valid photo ID and light woolens.",
		Pricing:        []model.PriceTier{{Label: "Adult", Price: "₹4,900"}},
		Highlights:     []string{"River boat cruise", "Resort stay"},
		Exclusions:     []string{"Personal snacks", "Camera fees"},
		Itinerary: []model.ItineraryDay{
			{
				Title:      "River cruise to Maredumilli",
				Facilities: "Breakfast, lunch & dinner",
				Stops: []model.ItineraryStop{
					{Time: "7:30 AM", Detail: "Depart Rajahmundry by road."},
					{Time: "10:00 AM", Detail: "Board river cruise boat."},
				},
			},
			{
				Title:      "Waterfalls & return",
				Facilities: "Breakfast & lunch",
				Stops: []model.ItineraryStop{
					{Detail: "Morning waterfall trail and afternoon drop."},
				},
			},
		},
		Active: true,
	})
	if err != nil {
		t.Fatalf("UpsertPackage with itinerary: %v", err)
	}
	if saved.ReportingPoint != "Rajahmundry Pushkar Ghat at 7:00 AM" ||
		saved.ImportantNotes != "Carry valid photo ID and light woolens." ||
		len(saved.Exclusions) != 2 ||
		len(saved.Itinerary) != 2 ||
		len(saved.Itinerary[0].Stops) != 2 ||
		saved.Itinerary[1].Stops[0].Time != "" {
		t.Fatalf("persisted package details mismatch: %+v", saved)
	}

	badCases := []model.Package{
		{
			Name: "No Day Title", Duration: "1 day", ImageID: photos[0].ID, Active: true,
			Itinerary: []model.ItineraryDay{{Title: "  ", Stops: []model.ItineraryStop{{Detail: "Cruise"}}}},
		},
		{
			Name: "Empty Day", Duration: "1 day", ImageID: photos[0].ID, Active: true,
			Itinerary: []model.ItineraryDay{{Title: "Day 1", Facilities: "", Stops: nil}},
		},
		{
			Name: "Empty Stop Detail", Duration: "1 day", ImageID: photos[0].ID, Active: true,
			Itinerary: []model.ItineraryDay{{Title: "Day 1", Stops: []model.ItineraryStop{{Time: "9:00 AM", Detail: "  "}}}},
		},
		{
			Name: "Too Many Exclusions", Duration: "1 day", ImageID: photos[0].ID, Active: true,
			Exclusions: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13"},
		},
	}
	for _, bad := range badCases {
		if _, err := st.UpsertPackage("", bad); err == nil {
			t.Fatalf("expected validation error for package %q", bad.Name)
		}
	}

	legacyPath := filepath.Join(t.TempDir(), "legacy-itinerary.db")
	legacyStore, err := New(WithDBPath(legacyPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("Open legacy seed: %v", err)
	}
	if _, err := legacyStore.DB().Exec(`
		CREATE TABLE packages_pre_itinerary (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			package_type TEXT NOT NULL DEFAULT 'sightseeing',
			persons INTEGER NOT NULL DEFAULT 1,
			duration TEXT NOT NULL,
			timing TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT '',
			pricing_json TEXT NOT NULL DEFAULT '[]',
			highlights_json TEXT NOT NULL DEFAULT '[]',
			image_id TEXT NOT NULL REFERENCES photos(id) ON DELETE RESTRICT,
			image_url TEXT NOT NULL DEFAULT '',
			active INTEGER NOT NULL DEFAULT 1,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
		INSERT INTO packages_pre_itinerary SELECT id, name, package_type, persons, duration, timing, summary, pricing_json, highlights_json, image_id, image_url, active, sort_order, created_at, updated_at FROM packages;
		DROP TABLE packages;
		ALTER TABLE packages_pre_itinerary RENAME TO packages;
	`); err != nil {
		t.Fatalf("simulate pre-itinerary schema: %v", err)
	}
	_ = legacyStore.Close()

	migrated, err := New(WithDBPath(legacyPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("reopen pre-itinerary db for auto-migration: %v", err)
	}
	defer migrated.Close()
	pkgs, err := migrated.ListPackages(false)
	if err != nil || len(pkgs) == 0 {
		t.Fatalf("expected migrated packages, got %+v err=%v", pkgs, err)
	}
	if pkgs[0].ReportingPoint != "" || len(pkgs[0].Exclusions) != 0 || len(pkgs[0].Itinerary) != 0 {
		t.Fatalf("expected empty default itinerary fields on legacy rows, got %+v", pkgs[0])
	}
}

func TestListBookingsPagePaginationDateAndTripFilters(t *testing.T) {
	st := openTestStore(t)
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	seedRow := func(name, phone, email, pkg, travelDate, status string, createdAt time.Time) *model.Booking {
		t.Helper()
		b, err := st.CreateBooking(model.BookingInput{
			CustomerName:  name,
			CustomerPhone: phone,
			CustomerEmail: email,
			PackageID:     "help",
			TravelDate:    travelDate,
			Guests:        2,
		})
		if err != nil {
			t.Fatalf("CreateBooking %s: %v", name, err)
		}
		if _, err := st.DB().Exec(
			`UPDATE bookings SET package_name = ?, status = ?, created_at = ? WHERE id = ?`,
			pkg, status, createdAt.UTC().Format(time.RFC3339), b.ID,
		); err != nil {
			t.Fatalf("backdate booking %s: %v", name, err)
		}
		return b
	}

	bRecent := seedRow("Ananya Rao", "+91 90001 11111", "ananya@example.com", "Sunset Cruise", today.AddDate(0, 0, 1).Format("2006-01-02"), "pending", now.Add(-10*time.Minute))
	bTwoHr := seedRow("Bharat Kumar", "+91 90002 22222", "bharat@example.com", "Village Ride", today.Format("2006-01-02"), "confirmed", now.Add(-90*time.Minute))
	bThreeDay := seedRow("Chitra Devi", "+91 90003 33333", "chitra@example.com", "Sunrise Boat", today.AddDate(0, 0, 4).Format("2006-01-02"), "pending", now.Add(-72*time.Hour))
	_ = seedRow("Deepak Nair", "+91 90004 44444", "deepak@example.com", "Lambasingi 3-Day", today.AddDate(0, 0, 20).Format("2006-01-02"), "completed", now.Add(-15*24*time.Hour))
	bEarlyBird := seedRow("Esha Verma", "+91 90005 55555", "esha@example.com", "Papikondalu Express", today.AddDate(0, 0, 1).Format("2006-01-02"), "confirmed", now.Add(-45*24*time.Hour))

	p1, err := st.ListBookingsPage(model.BookingQuery{Range: "all", Page: 1, PageSize: 2})
	if err != nil {
		t.Fatalf("ListBookingsPage p1: %v", err)
	}
	if p1.Total != 5 || p1.TotalPages != 3 || p1.Page != 1 || len(p1.Bookings) != 2 {
		t.Fatalf("unexpected page 1 metadata: %+v", p1)
	}
	if p1.Bookings[0].ID != bRecent.ID || p1.Bookings[1].ID != bTwoHr.ID {
		t.Fatalf("expected newest-first order, got %d, %d", p1.Bookings[0].ID, p1.Bookings[1].ID)
	}
	pClamped, err := st.ListBookingsPage(model.BookingQuery{Range: "all", Page: 99, PageSize: 2})
	if err != nil || pClamped.Page != 3 || len(pClamped.Bookings) != 1 || pClamped.Bookings[0].ID != bEarlyBird.ID {
		t.Fatalf("expected clamped last page 3 with oldest booking, got %+v err=%v", pClamped, err)
	}

	rMin, err := st.ListBookingsPage(model.BookingQuery{Range: "relative", LastValue: 30, LastUnit: "min"})
	if err != nil || rMin.Total != 1 || rMin.Bookings[0].ID != bRecent.ID {
		t.Fatalf("expected 1 booking in last 30 min, got %+v err=%v", rMin, err)
	}
	rHr, err := st.ListBookingsPage(model.BookingQuery{Range: "relative", LastValue: 2, LastUnit: "hr"})
	if err != nil || rHr.Total != 2 {
		t.Fatalf("expected 2 bookings in last 2 hr, got %+v err=%v", rHr, err)
	}
	rDay, err := st.ListBookingsPage(model.BookingQuery{Range: "relative", LastValue: 5, LastUnit: "day"})
	if err != nil || rDay.Total != 3 || rDay.Bookings[2].ID != bThreeDay.ID {
		t.Fatalf("expected 3 bookings in last 5 days, got %+v err=%v", rDay, err)
	}

	r7, _ := st.ListBookingsPage(model.BookingQuery{Range: "7d"})
	if r7.Total != 3 {
		t.Fatalf("expected 3 bookings in 7d, got %d", r7.Total)
	}
	r30, _ := st.ListBookingsPage(model.BookingQuery{Range: "30d"})
	if r30.Total != 4 {
		t.Fatalf("expected 4 bookings in 30d, got %d", r30.Total)
	}
	rCustom, err := st.ListBookingsPage(model.BookingQuery{
		Range: "custom",
		From:  now.Add(-2 * time.Hour).Format(time.RFC3339),
		To:    now.Add(-30 * time.Minute).Format(time.RFC3339),
	})
	if err != nil || rCustom.Total != 1 || rCustom.Bookings[0].ID != bTwoHr.ID {
		t.Fatalf("expected exact 1 booking in custom minute window, got %+v err=%v", rCustom, err)
	}

	tTomorrow, err := st.ListBookingsPage(model.BookingQuery{TripRange: "tomorrow"})
	if err != nil || tTomorrow.Total != 2 {
		t.Fatalf("expected 2 bookings for tomorrow trip date (incl. early-bird), got %+v err=%v", tTomorrow, err)
	}
	tTomorrowRecent, err := st.ListBookingsPage(model.BookingQuery{Range: "relative", LastValue: 30, LastUnit: "min", TripRange: "tomorrow"})
	if err != nil || tTomorrowRecent.Total != 1 || tTomorrowRecent.Bookings[0].ID != bRecent.ID {
		t.Fatalf("expected 1 booking combining booked<=30min AND trip=tomorrow, got %+v err=%v", tTomorrowRecent, err)
	}
	tToday, _ := st.ListBookingsPage(model.BookingQuery{TripRange: "today"})
	if tToday.Total != 1 || tToday.Bookings[0].ID != bTwoHr.ID {
		t.Fatalf("expected 1 trip departing today, got %+v", tToday)
	}
	tWeek, _ := st.ListBookingsPage(model.BookingQuery{TripRange: "week"})
	if tWeek.Total != 4 {
		t.Fatalf("expected 4 trips departing within this week (today..+6d), got %d", tWeek.Total)
	}
	tCustom, _ := st.ListBookingsPage(model.BookingQuery{
		TripRange: "custom",
		TripFrom:  today.AddDate(0, 0, 15).Format("2006-01-02"),
		TripTo:    today.AddDate(0, 0, 25).Format("2006-01-02"),
	})
	if tCustom.Total != 1 || tCustom.Bookings[0].PackageName != "Lambasingi 3-Day" {
		t.Fatalf("expected 1 trip in custom trip date range, got %+v", tCustom)
	}

	maskedPhone, _ := st.ListBookingsPage(model.BookingQuery{Range: "all", Search: "90001 11111", SearchMasked: true})
	if maskedPhone.Total != 0 {
		t.Fatalf("masked search leaked customer phone match: %+v", maskedPhone)
	}
	unmaskedPhone, _ := st.ListBookingsPage(model.BookingQuery{Range: "all", Search: "90001 11111", SearchMasked: false})
	if unmaskedPhone.Total != 1 || unmaskedPhone.Bookings[0].ID != bRecent.ID {
		t.Fatalf("unmasked search failed to match phone: %+v", unmaskedPhone)
	}
	maskedPkg, _ := st.ListBookingsPage(model.BookingQuery{Range: "all", Search: "sunset", SearchMasked: true})
	if maskedPkg.Total != 1 || maskedPkg.Bookings[0].ID != bRecent.ID {
		t.Fatalf("masked search failed to match package name: %+v", maskedPkg)
	}
}

func TestUpdateBookingActivityLogAndSoftDelete(t *testing.T) {
	st := openTestStore(t)

	b, err := st.CreateBooking(model.BookingInput{
		CustomerName:  "Priya Sharma",
		CustomerPhone: "+91 98765 11111",
		PackageID:     "help",
		TravelDate:    "2026-12-31",
		Guests:        4,
		Notes:         "Need vegetarian lunch",
	})
	if err != nil {
		t.Fatalf("CreateBooking: %v", err)
	}

	u1, err := st.UpdateBooking(b.ID, "pending", "Called guest, waiting for UPI advance.", "anildasari")
	if err != nil {
		t.Fatalf("UpdateBooking note-only: %v", err)
	}
	if u1.Status != "pending" || u1.AdminNoteCount != 1 || u1.LatestAdminNote != "Called guest, waiting for UPI advance." || len(u1.Activities) != 1 {
		t.Fatalf("unexpected note-only result: %+v", u1)
	}
	if u1.Activities[0].PreviousStatus != "" || u1.Activities[0].NewStatus != "" || u1.Activities[0].Author != "anildasari" {
		t.Fatalf("unexpected note-only activity: %+v", u1.Activities[0])
	}

	u2, err := st.UpdateBooking(b.ID, "confirmed", "Advance received via UPI. Assigned Boat #2.", "anildasari")
	if err != nil {
		t.Fatalf("UpdateBooking status+note: %v", err)
	}
	if u2.Status != "confirmed" || u2.AdminNoteCount != 2 || u2.LatestAdminNote != "Advance received via UPI. Assigned Boat #2." || len(u2.Activities) != 2 {
		t.Fatalf("unexpected status+note result: %+v", u2)
	}
	if u2.Activities[0].PreviousStatus != "pending" || u2.Activities[0].NewStatus != "confirmed" || u2.Activities[0].Note != "Advance received via UPI. Assigned Boat #2." {
		t.Fatalf("expected newest activity first with transition pending->confirmed, got %+v", u2.Activities[0])
	}

	u3, err := st.UpdateBooking(b.ID, "completed", "", "desk")
	if err != nil {
		t.Fatalf("UpdateBooking status-only: %v", err)
	}
	if u3.Status != "completed" || u3.AdminNoteCount != 2 || u3.LatestAdminNote != "Advance received via UPI. Assigned Boat #2." || len(u3.Activities) != 3 {
		t.Fatalf("unexpected status-only result: %+v", u3)
	}
	if u3.Activities[0].PreviousStatus != "confirmed" || u3.Activities[0].NewStatus != "completed" || u3.Activities[0].Note != "" || u3.Activities[0].Author != "desk" {
		t.Fatalf("unexpected status-only activity: %+v", u3.Activities[0])
	}

	page, err := st.ListBookingsPage(model.BookingQuery{Range: "all", Page: 1, PageSize: 20})
	if err != nil || len(page.Bookings) != 1 {
		t.Fatalf("ListBookingsPage: %+v err=%v", page, err)
	}
	if page.Bookings[0].AdminNoteCount != 2 || page.Bookings[0].LatestAdminNote != "Advance received via UPI. Assigned Boat #2." {
		t.Fatalf("expected summary note fields on ListBookingsPage, got %+v", page.Bookings[0])
	}

	u4, err := st.UpdateBooking(b.ID, "completed", "   ", "anildasari")
	if err != nil || len(u4.Activities) != 3 {
		t.Fatalf("expected idempotent no-op with 3 activities, got len=%d err=%v", len(u4.Activities), err)
	}

	longNote := strings.Repeat("a", model.MaxAdminNoteLength+1)
	if _, err := st.UpdateBooking(b.ID, "completed", longNote, "anildasari"); err == nil {
		t.Fatalf("expected error for overlong admin note")
	}

	if err := st.DeleteBooking(b.ID, "anildasari"); err != nil {
		t.Fatalf("DeleteBooking: %v", err)
	}
	if _, err := st.GetBookingByID(b.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for soft-deleted booking, got %v", err)
	}
	if _, err := st.UpdateBooking(b.ID, "cancelled", "Too late", "anildasari"); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound updating soft-deleted booking, got %v", err)
	}
	afterPage, err := st.ListBookingsPage(model.BookingQuery{Range: "all", Page: 1, PageSize: 20})
	if err != nil || afterPage.Total != 0 || len(afterPage.Bookings) != 0 {
		t.Fatalf("expected soft-deleted booking hidden from ListBookingsPage, got %+v err=%v", afterPage, err)
	}
	var keptName, keptNotes, deletedAt, deletedBy string
	if err := st.DB().QueryRow(`SELECT customer_name, notes, deleted_at, deleted_by FROM bookings WHERE id = ?`, b.ID).Scan(&keptName, &keptNotes, &deletedAt, &deletedBy); err != nil {
		t.Fatalf("expected soft-deleted booking row preserved in DB: %v", err)
	}
	if keptName != "Priya Sharma" || keptNotes != "Need vegetarian lunch" || deletedAt == "" || deletedBy != "anildasari" {
		t.Fatalf("unexpected preserved booking row: name=%q notes=%q deleted_at=%q deleted_by=%q", keptName, keptNotes, deletedAt, deletedBy)
	}
	var remaining int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM booking_activities WHERE booking_id = ?`, b.ID).Scan(&remaining); err != nil {
		t.Fatalf("count remaining activities: %v", err)
	}
	if remaining != 3 {
		t.Fatalf("expected all 3 booking_activities preserved after soft delete, got %d", remaining)
	}
}

func TestSoftDeletePackagePreservesDBDetailsAndReleasesPhoto(t *testing.T) {
	st := openTestStore(t)

	extraPhoto, err := st.AddPhoto("assets/packages/images/extra-softdel.jpg", "Dedicated package cover", "packages", "", false)
	if err != nil {
		t.Fatalf("AddPhoto: %v", err)
	}

	created, err := st.UpsertPackage("", model.Package{
		Name:           "Heritage River Expedition",
		PackageType:    "sightseeing",
		Persons:        4,
		Duration:       "2 Days",
		Timing:         "06:30 AM – 06:00 PM",
		Summary:        "Two-day guided river expedition.",
		ReportingPoint: "Main Boat Jetty, Pattiseema",
		ImportantNotes: "Carry light woolens.",
		ImageID:        extraPhoto.ID,
		Pricing:        []model.PriceTier{{Label: "Adult", Price: "₹2,400"}},
		Highlights:     []string{"Village lunch", "Boat guide"},
		Exclusions:     []string{"Personal expenses"},
		Itinerary: []model.ItineraryDay{
			{Title: "Day 1", Stops: []model.ItineraryStop{{Time: "07:00 AM", Detail: "Departure"}}},
		},
		Active: true,
	})
	if err != nil {
		t.Fatalf("UpsertPackage: %v", err)
	}

	if _, err := st.DeletePhoto(extraPhoto.ID); err == nil {
		t.Fatalf("expected error deleting photo referenced by live package")
	}

	beforeStats, err := st.GetDashboardStats()
	if err != nil {
		t.Fatalf("GetDashboardStats before: %v", err)
	}

	if err := st.DeletePackage(created.ID, "anildasari"); err != nil {
		t.Fatalf("DeletePackage: %v", err)
	}
	if err := st.DeletePackage(created.ID, "someone-else"); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting already soft-deleted package, got %v", err)
	}

	allLive, err := st.ListPackages(false)
	if err != nil {
		t.Fatalf("ListPackages(false): %v", err)
	}
	for _, p := range allLive {
		if p.ID == created.ID {
			t.Fatalf("soft-deleted package must not appear in ListPackages(false)")
		}
	}
	pubCfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig: %v", err)
	}
	for _, p := range pubCfg.Packages {
		if p.ID == created.ID {
			t.Fatalf("soft-deleted package must not appear in public site config")
		}
	}
	afterStats, err := st.GetDashboardStats()
	if err != nil || afterStats.ActivePackages != beforeStats.ActivePackages-1 {
		t.Fatalf("expected ActivePackages to decrement by 1, before=%d after=%+v err=%v", beforeStats.ActivePackages, afterStats, err)
	}

	if _, err := st.UpsertPackage(created.ID, *created); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound updating soft-deleted package, got %v", err)
	}
	if _, err := st.CreateBooking(model.BookingInput{
		CustomerName:  "Ravi",
		CustomerPhone: "+91 98765 99999",
		PackageID:     created.ID,
		TravelDate:    "2026-12-31",
		Guests:        2,
	}); err == nil {
		t.Fatalf("expected error booking a soft-deleted package")
	}

	liveIDs := make([]string, len(allLive))
	for i, p := range allLive {
		liveIDs[i] = p.ID
	}
	if _, err := st.ReorderPackages(liveIDs); err != nil {
		t.Fatalf("ReorderPackages after soft delete: %v", err)
	}

	if _, err := st.DeletePhoto(extraPhoto.ID); err != nil {
		t.Fatalf("expected photo referenced only by soft-deleted package to be deletable, got %v", err)
	}

	var dbName, dbSummary, dbItinerary, dbImageID, dbDeletedAt, dbDeletedBy string
	var dbActive int
	if err := st.DB().QueryRow(`
		SELECT name, summary, itinerary_json, image_id, active, deleted_at, deleted_by
		FROM packages WHERE id = ?`, created.ID,
	).Scan(&dbName, &dbSummary, &dbItinerary, &dbImageID, &dbActive, &dbDeletedAt, &dbDeletedBy); err != nil {
		t.Fatalf("expected soft-deleted package row preserved in DB: %v", err)
	}
	if dbName != "Heritage River Expedition" || dbSummary != "Two-day guided river expedition." || !strings.Contains(dbItinerary, "Departure") || dbImageID != extraPhoto.ID || dbActive != 0 || dbDeletedAt == "" || dbDeletedBy != "anildasari" {
		t.Fatalf("unexpected preserved package row: name=%q summary=%q itinerary=%q image_id=%q active=%d deleted_at=%q deleted_by=%q", dbName, dbSummary, dbItinerary, dbImageID, dbActive, dbDeletedAt, dbDeletedBy)
	}

	for len(allLive) > 1 {
		if err := st.DeletePackage(allLive[len(allLive)-1].ID, "anildasari"); err != nil {
			t.Fatalf("delete extra package: %v", err)
		}
		allLive = allLive[:len(allLive)-1]
	}
	if err := st.DeletePackage(allLive[0].ID, "anildasari"); err == nil {
		t.Fatalf("expected error deleting last remaining live package")
	}
}

func TestMigrateLegacyBookingsAndPackagesForSoftDelete(t *testing.T) {
	legacyPath := filepath.Join(t.TempDir(), "pre-soft-delete.db")
	seedPath := filepath.Join("..", "..", "..", "site-config.json")
	st, err := New(WithDBPath(legacyPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("Open seed: %v", err)
	}
	b, err := st.CreateBooking(model.BookingInput{
		CustomerName:  "Legacy Guest",
		CustomerPhone: "+91 90000 12345",
		PackageID:     "help",
		TravelDate:    "2026-12-31",
		Guests:        2,
	})
	if err != nil {
		t.Fatalf("CreateBooking: %v", err)
	}
	if _, err := st.DB().Exec(`
		PRAGMA foreign_keys = OFF;
		CREATE TABLE bookings_old (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			reference TEXT NOT NULL UNIQUE,
			customer_name TEXT NOT NULL,
			customer_phone TEXT NOT NULL,
			customer_email TEXT NOT NULL DEFAULT '',
			package_id TEXT,
			package_name TEXT NOT NULL,
			travel_date TEXT NOT NULL,
			guests INTEGER NOT NULL,
			notes TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			created_at TEXT NOT NULL
		);
		INSERT INTO bookings_old SELECT id, reference, customer_name, customer_phone, customer_email, package_id, package_name, travel_date, guests, notes, status, created_at FROM bookings;
		DROP TABLE bookings;
		ALTER TABLE bookings_old RENAME TO bookings;

		CREATE TABLE packages_old (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			package_type TEXT NOT NULL DEFAULT 'sightseeing',
			persons INTEGER NOT NULL DEFAULT 1,
			duration TEXT NOT NULL,
			timing TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT '',
			reporting_point TEXT NOT NULL DEFAULT '',
			important_notes TEXT NOT NULL DEFAULT '',
			pricing_json TEXT NOT NULL DEFAULT '[]',
			highlights_json TEXT NOT NULL DEFAULT '[]',
			exclusions_json TEXT NOT NULL DEFAULT '[]',
			itinerary_json TEXT NOT NULL DEFAULT '[]',
			image_id TEXT NOT NULL REFERENCES photos(id) ON DELETE RESTRICT,
			image_url TEXT NOT NULL DEFAULT '',
			active INTEGER NOT NULL DEFAULT 1,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
		INSERT INTO packages_old SELECT id, name, package_type, persons, duration, timing, summary, reporting_point, important_notes, pricing_json, highlights_json, exclusions_json, itinerary_json, image_id, image_url, active, sort_order, created_at, updated_at FROM packages;
		DROP TABLE packages;
		ALTER TABLE packages_old RENAME TO packages;
		PRAGMA foreign_keys = ON;
	`); err != nil {
		t.Fatalf("simulate legacy pre-soft-delete tables: %v", err)
	}
	_ = st.Close()

	migrated, err := New(WithDBPath(legacyPath), WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("reopen legacy DB for soft-delete migration: %v", err)
	}
	defer migrated.Close()

	fkRows, err := migrated.DB().Query("PRAGMA foreign_key_list(packages)")
	if err != nil {
		t.Fatalf("PRAGMA foreign_key_list(packages): %v", err)
	}
	fkCount := 0
	for fkRows.Next() {
		fkCount++
	}
	fkRows.Close()
	if fkCount != 0 {
		t.Fatalf("expected legacy FK removed from packages table, got %d FKs", fkCount)
	}

	if err := migrated.DeleteBooking(b.ID, "migrator"); err != nil {
		t.Fatalf("DeleteBooking after migration: %v", err)
	}
	pkgs, err := migrated.ListPackages(false)
	if err != nil || len(pkgs) < 2 {
		t.Fatalf("expected >=2 seeded packages, got %d err=%v", len(pkgs), err)
	}
	if err := migrated.DeletePackage(pkgs[len(pkgs)-1].ID, "migrator"); err != nil {
		t.Fatalf("DeletePackage after migration: %v", err)
	}
	var bDelBy, pDelBy string
	if err := migrated.DB().QueryRow(`SELECT deleted_by FROM bookings WHERE id = ?`, b.ID).Scan(&bDelBy); err != nil || bDelBy != "migrator" {
		t.Fatalf("expected migrated booking soft-deleted by migrator, got %q err=%v", bDelBy, err)
	}
	if err := migrated.DB().QueryRow(`SELECT deleted_by FROM packages WHERE id = ?`, pkgs[len(pkgs)-1].ID).Scan(&pDelBy); err != nil || pDelBy != "migrator" {
		t.Fatalf("expected migrated package soft-deleted by migrator, got %q err=%v", pDelBy, err)
	}
}

func TestMediaAssetCRUDAndValidation(t *testing.T) {
	st := openTestStore(t)

	if _, err := st.GetMediaAsset("missing.png"); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing asset, got %v", err)
	}

	payload := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x01, 0x02, 0x03}
	if err := st.SaveMediaAsset(model.MediaAsset{
		Filename:    "photo-1.png",
		ContentType: "image/png",
		Data:        payload,
	}); err != nil {
		t.Fatalf("SaveMediaAsset: %v", err)
	}

	got, err := st.GetMediaAsset("photo-1.png")
	if err != nil {
		t.Fatalf("GetMediaAsset: %v", err)
	}
	if got.Filename != "photo-1.png" || got.ContentType != "image/png" || !bytes.Equal(got.Data, payload) || got.SizeBytes != int64(len(payload)) {
		t.Fatalf("unexpected media asset: %+v", got)
	}

	// Upsert overwrites bytes cleanly
	updatedPayload := append([]byte(nil), payload...)
	updatedPayload = append(updatedPayload, 0x04, 0x05)
	if err := st.SaveMediaAsset(model.MediaAsset{Filename: "photo-1.png", Data: updatedPayload}); err != nil {
		t.Fatalf("SaveMediaAsset upsert: %v", err)
	}
	got, err = st.GetMediaAsset("photo-1.png")
	if err != nil || !bytes.Equal(got.Data, updatedPayload) || got.ContentType != "image/png" {
		t.Fatalf("unexpected upserted media asset: %+v err=%v", got, err)
	}

	// Reject traversal / invalid filenames and empty data
	if err := st.SaveMediaAsset(model.MediaAsset{Filename: "../escape.png", Data: payload}); err == nil {
		t.Fatalf("expected error for traversal filename")
	}
	if err := st.SaveMediaAsset(model.MediaAsset{Filename: "empty.png", Data: nil}); err == nil {
		t.Fatalf("expected error for empty payload")
	}

	// Delete is idempotent
	if err := st.DeleteMediaAsset("photo-1.png"); err != nil {
		t.Fatalf("DeleteMediaAsset: %v", err)
	}
	if err := st.DeleteMediaAsset("photo-1.png"); err != nil {
		t.Fatalf("DeleteMediaAsset second call should be idempotent: %v", err)
	}
	if _, err := st.GetMediaAsset("photo-1.png"); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
