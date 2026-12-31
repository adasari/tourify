package cache

import (
	"sync"
	"testing"
	"time"

	"boat-tourism/internal/model"
)

type countingStore struct {
	mu    sync.Mutex
	calls map[string]int

	demo         bool
	business     model.Business
	labels       model.SiteLabels
	photos       []model.Photo
	packages     []model.Package
	testimonials []model.Testimonial
	bookings     []model.Booking
}

func newCountingStore() *countingStore {
	return &countingStore{
		calls:    make(map[string]int),
		demo:     true,
		business: model.Business{Name: "River & Reed", Phone: "+91 98765 43210"},
		labels:   model.DefaultSiteLabels(),
		photos:   []model.Photo{{ID: "p1", Src: "assets/home/images/lake.jpg", Alt: "Lake", Folder: "home", Enabled: true}},
		packages: []model.Package{{
			ID:         "pkg1",
			Name:       "Day Cruise",
			Duration:   "1 Day",
			ImageID:    "p1",
			Pricing:    []model.PriceTier{{Label: "Adult", Price: "₹1,200"}},
			Highlights: []string{"Lunch included"},
			Active:     true,
		}},
		testimonials: []model.Testimonial{{ID: "t1", Quote: "Wonderful trip", Author: "Ananya", Rating: 5, Active: true}},
		bookings:     []model.Booking{{ID: 1, Reference: "RR-1", CustomerName: "Meera", Status: "pending"}},
	}
}

func (s *countingStore) inc(name string) {
	s.mu.Lock()
	s.calls[name]++
	s.mu.Unlock()
}

func (s *countingStore) count(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[name]
}

func (s *countingStore) AuthenticateAdmin(u, p string) (*model.AdminUser, error) {
	s.inc("AuthenticateAdmin")
	return &model.AdminUser{ID: 1, Username: u}, nil
}
func (s *countingStore) ChangeAdminPassword(int64, string, string) error {
	s.inc("ChangeAdminPassword")
	return nil
}
func (s *countingStore) CreateSession(int64) (string, error) {
	s.inc("CreateSession")
	return "tok", nil
}
func (s *countingStore) GetSessionUser(string) (*model.AdminUser, error) {
	s.inc("GetSessionUser")
	return &model.AdminUser{ID: 1, Username: "admin"}, nil
}
func (s *countingStore) DeleteSession(string) error {
	s.inc("DeleteSession")
	return nil
}
func (s *countingStore) DeleteOtherSessions(int64, string) error {
	s.inc("DeleteOtherSessions")
	return nil
}

func (s *countingStore) GetSettings() (*model.SiteSettings, error) {
	s.inc("GetSettings")
	return &model.SiteSettings{
		Demo:     s.demo,
		Business: s.business,
		Labels:   s.labels,
		Theme:    model.DefaultSiteTheme(),
		Features: model.DefaultSiteFeatures(),
		Sections: model.DefaultSiteSections(),
	}, nil
}
func (s *countingStore) UpdateSettings(payload model.SettingsPayload) (*model.SiteSettings, error) {
	s.inc("UpdateSettings")
	s.business = payload.Business
	if payload.Demo != nil {
		s.demo = *payload.Demo
	}
	if payload.Labels != nil {
		s.labels = *payload.Labels
	}
	return &model.SiteSettings{
		Demo:     s.demo,
		Business: s.business,
		Labels:   s.labels,
		Theme:    model.DefaultSiteTheme(),
		Features: model.DefaultSiteFeatures(),
		Sections: model.DefaultSiteSections(),
	}, nil
}

func (s *countingStore) ListPhotos() ([]model.Photo, error) {
	s.inc("ListPhotos")
	return clonePhotos(s.photos), nil
}
func (s *countingStore) AddPhoto(src, alt, folder, category string, enabled bool) (*model.Photo, error) {
	s.inc("AddPhoto")
	p := model.Photo{ID: "p2", Src: src, Alt: alt, Folder: folder, Category: category, Enabled: enabled}
	s.photos = append(s.photos, p)
	return &p, nil
}
func (s *countingStore) UpdatePhoto(id string, alt, folder, category *string, enabled *bool) (*model.Photo, error) {
	s.inc("UpdatePhoto")
	if alt != nil {
		s.photos[0].Alt = *alt
	}
	if category != nil {
		s.photos[0].Category = *category
	}
	cp := s.photos[0]
	return &cp, nil
}
func (s *countingStore) ReorderPhotos(ids []string) ([]model.Photo, error) {
	s.inc("ReorderPhotos")
	return clonePhotos(s.photos), nil
}
func (s *countingStore) DeletePhoto(id string) (*model.Photo, error) {
	s.inc("DeletePhoto")
	cp := s.photos[0]
	return &cp, nil
}

func (s *countingStore) ListPackages(activeOnly bool) ([]model.Package, error) {
	s.inc("ListPackages")
	return clonePackages(s.packages), nil
}
func (s *countingStore) UpsertPackage(id string, input model.Package) (*model.Package, error) {
	s.inc("UpsertPackage")
	s.packages[0].Name = input.Name
	cp := clonePackage(s.packages[0])
	return &cp, nil
}
func (s *countingStore) ReorderPackages(ids []string) ([]model.Package, error) {
	s.inc("ReorderPackages")
	return clonePackages(s.packages), nil
}
func (s *countingStore) DeletePackage(id, deletedBy string) error {
	s.inc("DeletePackage")
	return nil
}

func (s *countingStore) ListTestimonials(activeOnly bool) ([]model.Testimonial, error) {
	s.inc("ListTestimonials")
	return cloneTestimonials(s.testimonials), nil
}
func (s *countingStore) UpsertTestimonial(id string, input model.Testimonial) (*model.Testimonial, error) {
	s.inc("UpsertTestimonial")
	s.testimonials[0].Quote = input.Quote
	cp := s.testimonials[0]
	return &cp, nil
}
func (s *countingStore) ReorderTestimonials(ids []string) ([]model.Testimonial, error) {
	s.inc("ReorderTestimonials")
	return cloneTestimonials(s.testimonials), nil
}
func (s *countingStore) DeleteTestimonial(id string) error {
	s.inc("DeleteTestimonial")
	return nil
}

func (s *countingStore) GetPublicSiteConfig() (*model.SiteConfig, error) {
	s.inc("GetPublicSiteConfig")
	return &model.SiteConfig{
		Version:      2,
		Demo:         s.demo,
		Business:     s.business,
		Labels:       s.labels,
		Photos:       clonePhotos(s.photos),
		Packages:     clonePackages(s.packages),
		Testimonials: cloneTestimonials(s.testimonials),
	}, nil
}

func (s *countingStore) CreateBooking(in model.BookingInput) (*model.Booking, error) {
	s.inc("CreateBooking")
	b := model.Booking{ID: int64(len(s.bookings) + 1), Reference: "RR-NEW", CustomerName: in.CustomerName, Status: "pending"}
	s.bookings = append(s.bookings, b)
	return &b, nil
}
func (s *countingStore) ListBookings(rangeFilter, statusFilter string) ([]model.Booking, error) {
	s.inc("ListBookings")
	return cloneBookings(s.bookings), nil
}
func (s *countingStore) ListBookingsPage(query model.BookingQuery) (*model.BookingPage, error) {
	s.inc("ListBookingsPage")
	nq := model.NormalizeBookingQuery(query)
	all := cloneBookings(s.bookings)
	total := len(all)
	totalPages := (total + nq.PageSize - 1) / nq.PageSize
	if totalPages < 1 {
		totalPages = 1
	}
	page := nq.Page
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * nq.PageSize
	end := start + nq.PageSize
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	return &model.BookingPage{
		Bookings:   all[start:end],
		Total:      total,
		Page:       page,
		PageSize:   nq.PageSize,
		TotalPages: totalPages,
	}, nil
}
func (s *countingStore) GetBookingByID(id int64) (*model.Booking, error) {
	s.inc("GetBookingByID")
	return cloneBooking(&s.bookings[0]), nil
}
func (s *countingStore) UpdateBooking(id int64, status, note, author string) (*model.Booking, error) {
	s.inc("UpdateBooking")
	prev := s.bookings[0].Status
	if status != "" {
		s.bookings[0].Status = status
	}
	if note != "" || (status != "" && status != prev) {
		act := model.BookingActivity{
			ID:        int64(len(s.bookings[0].Activities) + 1),
			BookingID: id,
			Author:    author,
			Note:      note,
		}
		if status != "" && status != prev {
			act.PreviousStatus = prev
			act.NewStatus = status
		}
		s.bookings[0].Activities = append([]model.BookingActivity{act}, s.bookings[0].Activities...)
		if note != "" {
			s.bookings[0].AdminNoteCount++
			s.bookings[0].LatestAdminNote = note
		}
	}
	return cloneBooking(&s.bookings[0]), nil
}
func (s *countingStore) UpdateBookingStatus(id int64, status string) (*model.Booking, error) {
	s.inc("UpdateBookingStatus")
	s.bookings[0].Status = status
	return cloneBooking(&s.bookings[0]), nil
}
func (s *countingStore) DeleteBooking(id int64, deletedBy string) error {
	s.inc("DeleteBooking")
	return nil
}
func (s *countingStore) GetDashboardStats() (*model.DashboardStats, error) {
	s.inc("GetDashboardStats")
	return &model.DashboardStats{TotalBookings: len(s.bookings), ActivePackages: len(s.packages)}, nil
}

func TestCachedStoreReducesDBCallsExpiresAfterTTLAndInvalidatesOnWrite(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	base := newCountingStore()
	mem := NewMemoryWithClock(10*time.Minute, 64, func() time.Time { return now })
	cs := NewCachedStore(base, mem, 10*time.Minute)

	// Repeated reads hit cache -> only 1 DB call
	for i := 0; i < 5; i++ {
		cfg, err := cs.GetPublicSiteConfig()
		if err != nil {
			t.Fatalf("GetPublicSiteConfig: %v", err)
		}
		// Mutate returned object to verify deep-copy isolation
		cfg.Business.Name = "MUTATED"
		cfg.Packages[0].Highlights[0] = "MUTATED"
	}
	if got := base.count("GetPublicSiteConfig"); got != 1 {
		t.Fatalf("expected 1 DB call for 5 cached reads, got %d", got)
	}
	cfgCheck, _ := cs.GetPublicSiteConfig()
	if cfgCheck.Business.Name != "River & Reed" || cfgCheck.Packages[0].Highlights[0] != "Lunch included" {
		t.Fatalf("caller mutation polluted cached value: %+v", cfgCheck)
	}

	// After 10m TTL elapses, next read refreshes from DB
	now = now.Add(10 * time.Minute)
	if _, err := cs.GetPublicSiteConfig(); err != nil {
		t.Fatalf("GetPublicSiteConfig post-TTL: %v", err)
	}
	if got := base.count("GetPublicSiteConfig"); got != 2 {
		t.Fatalf("expected 2nd DB call after 10m TTL expiry, got %d", got)
	}

	// Admin mutations immediately invalidate affected read caches
	if _, err := cs.UpdateSettings(model.SettingsPayload{Business: model.Business{Name: "Updated Boat Co"}}); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	updatedCfg, _ := cs.GetPublicSiteConfig()
	if updatedCfg.Business.Name != "Updated Boat Co" || base.count("GetPublicSiteConfig") != 3 {
		t.Fatalf("expected immediate cache invalidation after UpdateSettings: name=%q calls=%d", updatedCfg.Business.Name, base.count("GetPublicSiteConfig"))
	}

	// Testimonial mutation invalidates testimonials + public site config
	_, _ = cs.ListTestimonials(false)
	_, _ = cs.ListTestimonials(false)
	if base.count("ListTestimonials") != 1 {
		t.Fatalf("expected 1 ListTestimonials DB call, got %d", base.count("ListTestimonials"))
	}
	_, _ = cs.UpsertTestimonial("t1", model.Testimonial{Quote: "Fresh review"})
	tList, _ := cs.ListTestimonials(false)
	if tList[0].Quote != "Fresh review" || base.count("ListTestimonials") != 2 {
		t.Fatalf("expected ListTestimonials cache invalidation after UpsertTestimonial")
	}
	pubAfterT, _ := cs.GetPublicSiteConfig()
	if pubAfterT.Testimonials[0].Quote != "Fresh review" {
		t.Fatalf("expected public site cache invalidation after UpsertTestimonial")
	}

	// Bookings + dashboard stats caching & invalidation
	_, _ = cs.ListBookings("30d", "invalid-status-ignored")
	_, _ = cs.ListBookings("30d", "all") // normalized to same key!
	if base.count("ListBookings") != 1 {
		t.Fatalf("expected normalized booking list key to hit cache, got %d DB calls", base.count("ListBookings"))
	}
	_, _ = cs.GetDashboardStats()
	_, _ = cs.GetDashboardStats()
	if base.count("GetDashboardStats") != 1 {
		t.Fatalf("expected 1 GetDashboardStats DB call, got %d", base.count("GetDashboardStats"))
	}
	_, _ = cs.CreateBooking(model.BookingInput{CustomerName: "Kiran"})
	stats, _ := cs.GetDashboardStats()
	if stats.TotalBookings != 2 || base.count("GetDashboardStats") != 2 {
		t.Fatalf("expected dashboard stats invalidation after CreateBooking: stats=%+v calls=%d", stats, base.count("GetDashboardStats"))
	}
	bookings, _ := cs.ListBookings("30d", "all")
	if len(bookings) != 2 || base.count("ListBookings") != 2 {
		t.Fatalf("expected bookings list invalidation after CreateBooking")
	}

	// Auth/session calls ALWAYS bypass cache
	_, _ = cs.GetSessionUser("tok")
	_, _ = cs.GetSessionUser("tok")
	if base.count("GetSessionUser") != 2 {
		t.Fatalf("session checks must never be cached, got %d DB calls", base.count("GetSessionUser"))
	}
}

func TestWrapStoreDisabledBypassesCacheCompletely(t *testing.T) {
	base := newCountingStore()
	wrapped := WrapStore(base, Config{Enabled: false, TTL: 10 * time.Minute})
	if wrapped != base {
		t.Fatalf("expected WrapStore with Enabled=false to return underlying store directly")
	}
	for i := 0; i < 3; i++ {
		_, _ = wrapped.GetPublicSiteConfig()
	}
	if base.count("GetPublicSiteConfig") != 3 {
		t.Fatalf("expected every read to hit DB when cache disabled, got %d", base.count("GetPublicSiteConfig"))
	}
}

func TestListBookingsPageCacheHitInvalidationAndRelativeBypass(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	base := newCountingStore()
	mem := NewMemoryWithClock(10*time.Minute, 64, func() time.Time { return now })
	cs := NewCachedStore(base, mem, 10*time.Minute)

	// Non-relative paginated query caches repeat calls
	q := model.BookingQuery{Range: "7d", TripRange: "tomorrow", Page: 1, PageSize: 20}
	if _, err := cs.ListBookingsPage(q); err != nil {
		t.Fatalf("ListBookingsPage 1: %v", err)
	}
	if _, err := cs.ListBookingsPage(q); err != nil {
		t.Fatalf("ListBookingsPage 2: %v", err)
	}
	if got := base.count("ListBookingsPage"); got != 1 {
		t.Fatalf("expected 1 DB call for cached paginated bookings, got %d", got)
	}

	// CreateBooking invalidates cached pages
	_, _ = cs.CreateBooking(model.BookingInput{CustomerName: "Sita"})
	pageAfter, err := cs.ListBookingsPage(q)
	if err != nil || pageAfter.Total != 2 || base.count("ListBookingsPage") != 2 {
		t.Fatalf("expected cache invalidation after CreateBooking, total=%d calls=%d err=%v", pageAfter.Total, base.count("ListBookingsPage"), err)
	}

	// Relative minute/hour windows ALWAYS bypass cache so sliding cutoffs stay live
	relQ := model.BookingQuery{Range: "relative", LastValue: 15, LastUnit: "min", Page: 1, PageSize: 20}
	_, _ = cs.ListBookingsPage(relQ)
	_, _ = cs.ListBookingsPage(relQ)
	if got := base.count("ListBookingsPage"); got != 4 {
		t.Fatalf("expected relative booking queries to bypass cache (4 total calls), got %d", got)
	}

	// UpdateBooking invalidates cached pages & booking detail and clones Activities safely
	_, _ = cs.ListBookingsPage(q) // cache hit (still 4 calls)
	updated, err := cs.UpdateBooking(1, "confirmed", "Boat #3 assigned", "admin")
	if err != nil || updated.AdminNoteCount != 1 || len(updated.Activities) != 1 {
		t.Fatalf("UpdateBooking failed: %+v err=%v", updated, err)
	}
	updated.Activities[0].Note = "MUTATED"
	pageAfterNote, err := cs.ListBookingsPage(q)
	if err != nil || base.count("ListBookingsPage") != 5 || pageAfterNote.Bookings[0].LatestAdminNote != "Boat #3 assigned" {
		t.Fatalf("expected UpdateBooking to invalidate cached page and preserve original note, got calls=%d page=%+v err=%v", base.count("ListBookingsPage"), pageAfterNote, err)
	}
}
