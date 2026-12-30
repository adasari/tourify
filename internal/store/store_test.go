package store

import (
	"path/filepath"
	"testing"
	"time"

	"boat-tourism/internal/model"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	seedPath := filepath.Join("..", "..", "site-config.json")
	st, err := Open(dbPath, seedPath)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestSeedAndSiteConfig(t *testing.T) {
	st := openTestStore(t)
	cfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig: %v", err)
	}
	if cfg.Business.Name == "" || len(cfg.Photos) == 0 || len(cfg.Packages) == 0 {
		t.Fatalf("expected seeded config, got: %+v", cfg)
	}
}

func TestAdminAuthAndPasswordUpdate(t *testing.T) {
	st := openTestStore(t)
	finalUser, _, err := st.EnsureAdminUser("admin", "InitialPass123!", false)
	if err != nil || finalUser != "admin" {
		t.Fatalf("EnsureAdminUser finalUser=%q err=%v", finalUser, err)
	}
	user, err := st.AuthenticateAdmin("admin", "InitialPass123!")
	if err != nil || user == nil {
		t.Fatalf("AuthenticateAdmin failed: %v", err)
	}
	if bad, _ := st.AuthenticateAdmin("admin", "wrong"); bad != nil {
		t.Fatalf("expected wrong password to fail")
	}

	s1, err := st.CreateSession(user.ID)
	if err != nil {
		t.Fatalf("CreateSession s1: %v", err)
	}
	s2, err := st.CreateSession(user.ID)
	if err != nil {
		t.Fatalf("CreateSession s2: %v", err)
	}
	if err := st.ChangeAdminPassword(user.ID, "InitialPass123!", "UpdatedPass456!"); err != nil {
		t.Fatalf("ChangeAdminPassword: %v", err)
	}
	if err := st.DeleteOtherSessions(user.ID, s1); err != nil {
		t.Fatalf("DeleteOtherSessions: %v", err)
	}
	if u, _ := st.GetSessionUser(s1); u == nil {
		t.Fatalf("current session should remain valid after DeleteOtherSessions")
	}
	if u, _ := st.GetSessionUser(s2); u != nil {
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
	if _, err := st.db.Exec(`UPDATE bookings SET created_at = ? WHERE id = ?`, oldStamp, older.ID); err != nil {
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

	if err := st.DeleteBooking(older.ID); err != nil {
		t.Fatalf("DeleteBooking: %v", err)
	}
}

func TestPackageAndPhotoConstraints(t *testing.T) {
	st := openTestStore(t)
	photos, err := st.ListPhotos()
	if err != nil || len(photos) == 0 {
		t.Fatalf("ListPhotos: %v", err)
	}

	// Photo referenced by a package cannot be deleted
	if _, err := st.DeletePhoto(photos[0].ID); err == nil {
		t.Fatalf("expected error deleting photo referenced by package")
	}

	// Create inactive package with packageType, persons, and external imageUrl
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

	// Reject unsafe imageUrl, invalid packageType, and out-of-range persons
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

	// Auto-migrate legacy packages table lacking package_type, persons, and image_url
	legacyPath := filepath.Join(t.TempDir(), "legacy.db")
	legacyStore, err := Open(legacyPath, filepath.Join("..", "..", "site-config.json"))
	if err != nil {
		t.Fatalf("Open legacy seed: %v", err)
	}
	if _, err := legacyStore.db.Exec(`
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
	migrated, err := Open(legacyPath, filepath.Join("..", "..", "site-config.json"))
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

	// Update settings with secondaryPhone and custom site labels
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

	// Update Theme, Features, Logo, and Sections (Phase 1 + Phase 2 persistence)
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
	// Booking with 250 guests should succeed when BookingMaxGuests = 500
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

	// Auto-migrate legacy business_settings table lacking labels_json and customization columns
	legacySettingsPath := filepath.Join(t.TempDir(), "legacy-settings.db")
	legacySettingsStore, err := Open(legacySettingsPath, filepath.Join("..", "..", "site-config.json"))
	if err != nil {
		t.Fatalf("Open legacy settings db: %v", err)
	}
	if _, err := legacySettingsStore.db.Exec(`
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
	migratedSettings, err := Open(legacySettingsPath, filepath.Join("..", "..", "site-config.json"))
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

	// Create a new active testimonial with explicit rating 0 ("Hide stars")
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

	// Hide the newly created testimonial and ensure public config excludes inactive items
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

	// Reorder testimonials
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

	// Reject invalid rating and blank/overlong quote
	if _, err := st.UpsertTestimonial("", model.Testimonial{Quote: "Great trip", Rating: 6, Active: true}); err == nil {
		t.Fatalf("expected error for rating 6")
	}
	if _, err := st.UpsertTestimonial("", model.Testimonial{Quote: "   ", Rating: 5, Active: true}); err == nil {
		t.Fatalf("expected error for blank quote")
	}
	longQuote := "a"
	for len(longQuote) <= 180 {
		longQuote += "abcdefghij"
	}
	if _, err := st.UpsertTestimonial("", model.Testimonial{Quote: longQuote, Rating: 5, Active: true}); err == nil {
		t.Fatalf("expected error for >180 char quote")
	}

	// Delete created testimonial
	if err := st.DeleteTestimonial(created.ID); err != nil {
		t.Fatalf("DeleteTestimonial: %v", err)
	}

	// Migrate legacy per-photo testimonial columns into standalone testimonials table once
	legacyPath := filepath.Join(t.TempDir(), "legacy-photo-quotes.db")
	legacyStore, err := Open(legacyPath, filepath.Join("..", "..", "site-config.json"))
	if err != nil {
		t.Fatalf("Open legacy db: %v", err)
	}
	if _, err := legacyStore.db.Exec(`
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
	migrated, err := Open(legacyPath, filepath.Join("..", "..", "site-config.json"))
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

	// Verify seeded 3-day package loads with reporting point, notes, exclusions, and 3 itinerary days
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

	// Upsert package with multi-day itinerary, reportingPoint, importantNotes, and exclusions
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

	// Reject invalid itinerary & exclusions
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

	// Legacy migration test: packages table before reporting_point / important_notes / exclusions_json / itinerary_json
	legacyPath := filepath.Join(t.TempDir(), "legacy-itinerary.db")
	legacyStore, err := Open(legacyPath, filepath.Join("..", "..", "site-config.json"))
	if err != nil {
		t.Fatalf("Open legacy seed: %v", err)
	}
	if _, err := legacyStore.db.Exec(`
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

	migrated, err := Open(legacyPath, filepath.Join("..", "..", "site-config.json"))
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

