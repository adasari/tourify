package cache

import (
	"fmt"
	"strings"
	"time"

	"boat-tourism/internal/model"
)

const (
	keySitePublic         = "site:public"
	keySettings           = "settings"
	keyPhotosAll          = "photos:all"
	keyPackagesAll        = "packages:all"
	keyPackagesActive     = "packages:active"
	keyTestimonialsAll    = "testimonials:all"
	keyTestimonialsActive = "testimonials:active"
	keyDashboardStats     = "dashboard:stats"
	prefixBookings        = "bookings:"
)

type BackingStore interface {
	AuthenticateAdmin(username, password string) (*model.AdminUser, error)
	ChangeAdminPassword(userID int64, currentPassword, newPassword string) error
	CreateSession(userID int64) (string, error)
	GetSessionUser(rawToken string) (*model.AdminUser, error)
	DeleteSession(rawToken string) error
	DeleteOtherSessions(userID int64, keepRawToken string) error

	GetSettings() (*model.SiteSettings, error)
	UpdateSettings(payload model.SettingsPayload) (*model.SiteSettings, error)

	ListPhotos() ([]model.Photo, error)
	AddPhoto(src, alt, folder, category string, enabled bool) (*model.Photo, error)
	UpdatePhoto(id string, alt, folder, category *string, enabled *bool) (*model.Photo, error)
	ReorderPhotos(ids []string) ([]model.Photo, error)
	DeletePhoto(id string) (*model.Photo, error)

	ListPackages(activeOnly bool) ([]model.Package, error)
	UpsertPackage(id string, input model.Package) (*model.Package, error)
	ReorderPackages(ids []string) ([]model.Package, error)
	DeletePackage(id, deletedBy string) error

	ListTestimonials(activeOnly bool) ([]model.Testimonial, error)
	UpsertTestimonial(id string, input model.Testimonial) (*model.Testimonial, error)
	ReorderTestimonials(ids []string) ([]model.Testimonial, error)
	DeleteTestimonial(id string) error

	GetPublicSiteConfig() (*model.SiteConfig, error)

	CreateBooking(in model.BookingInput) (*model.Booking, error)
	ListBookings(rangeFilter, statusFilter string) ([]model.Booking, error)
	ListBookingsPage(query model.BookingQuery) (*model.BookingPage, error)
	GetBookingByID(id int64) (*model.Booking, error)
	UpdateBooking(id int64, status, note, author string) (*model.Booking, error)
	UpdateBookingStatus(id int64, status string) (*model.Booking, error)
	DeleteBooking(id int64, deletedBy string) error
	GetDashboardStats() (*model.DashboardStats, error)
}

type CachedStore struct {
	base  BackingStore
	cache Cache
	ttl   time.Duration
}

// WrapStore returns the underlying store directly when caching is disabled, or wraps it in a CachedStore when enabled.
func WrapStore(base BackingStore, cfg Config) BackingStore {
	if !cfg.Enabled {
		return base
	}
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return NewCachedStore(base, New(cfg), ttl)
}

func NewCachedStore(base BackingStore, c Cache, ttl time.Duration) *CachedStore {
	if c == nil {
		c = NoopCache{}
	}
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return &CachedStore{
		base:  base,
		cache: c,
		ttl:   ttl,
	}
}

func (s *CachedStore) Cache() Cache {
	return s.cache
}

// Auth and session methods always bypass the cache so revocation and password changes apply immediately.

func (s *CachedStore) AuthenticateAdmin(username, password string) (*model.AdminUser, error) {
	return s.base.AuthenticateAdmin(username, password)
}

func (s *CachedStore) ChangeAdminPassword(userID int64, currentPassword, newPassword string) error {
	return s.base.ChangeAdminPassword(userID, currentPassword, newPassword)
}

func (s *CachedStore) CreateSession(userID int64) (string, error) {
	return s.base.CreateSession(userID)
}

func (s *CachedStore) GetSessionUser(rawToken string) (*model.AdminUser, error) {
	return s.base.GetSessionUser(rawToken)
}

func (s *CachedStore) DeleteSession(rawToken string) error {
	return s.base.DeleteSession(rawToken)
}

func (s *CachedStore) DeleteOtherSessions(userID int64, keepRawToken string) error {
	return s.base.DeleteOtherSessions(userID, keepRawToken)
}

// Settings

func (s *CachedStore) GetSettings() (*model.SiteSettings, error) {
	if v, ok := s.cache.Get(keySettings); ok {
		return cloneSiteSettings(v.(*model.SiteSettings)), nil
	}
	settings, err := s.base.GetSettings()
	if err != nil {
		return nil, err
	}
	s.cache.Set(keySettings, cloneSiteSettings(settings), s.ttl)
	return settings, nil
}

func (s *CachedStore) UpdateSettings(payload model.SettingsPayload) (*model.SiteSettings, error) {
	settings, err := s.base.UpdateSettings(payload)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keySettings, keySitePublic)
	return settings, nil
}

// Photos

func (s *CachedStore) ListPhotos() ([]model.Photo, error) {
	if v, ok := s.cache.Get(keyPhotosAll); ok {
		return clonePhotos(v.([]model.Photo)), nil
	}
	photos, err := s.base.ListPhotos()
	if err != nil {
		return nil, err
	}
	s.cache.Set(keyPhotosAll, clonePhotos(photos), s.ttl)
	return photos, nil
}

func (s *CachedStore) AddPhoto(src, alt, folder, category string, enabled bool) (*model.Photo, error) {
	photo, err := s.base.AddPhoto(src, alt, folder, category, enabled)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keyPhotosAll, keySitePublic)
	return photo, nil
}

func (s *CachedStore) UpdatePhoto(id string, alt, folder, category *string, enabled *bool) (*model.Photo, error) {
	photo, err := s.base.UpdatePhoto(id, alt, folder, category, enabled)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keyPhotosAll, keySitePublic)
	return photo, nil
}

func (s *CachedStore) ReorderPhotos(ids []string) ([]model.Photo, error) {
	photos, err := s.base.ReorderPhotos(ids)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keyPhotosAll, keySitePublic)
	return photos, nil
}

func (s *CachedStore) DeletePhoto(id string) (*model.Photo, error) {
	photo, err := s.base.DeletePhoto(id)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keyPhotosAll, keySitePublic)
	return photo, nil
}

// Packages

func (s *CachedStore) ListPackages(activeOnly bool) ([]model.Package, error) {
	key := keyPackagesAll
	if activeOnly {
		key = keyPackagesActive
	}
	if v, ok := s.cache.Get(key); ok {
		return clonePackages(v.([]model.Package)), nil
	}
	pkgs, err := s.base.ListPackages(activeOnly)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, clonePackages(pkgs), s.ttl)
	return pkgs, nil
}

func (s *CachedStore) UpsertPackage(id string, input model.Package) (*model.Package, error) {
	pkg, err := s.base.UpsertPackage(id, input)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keyPackagesAll, keyPackagesActive, keySitePublic, keyDashboardStats)
	return pkg, nil
}

func (s *CachedStore) ReorderPackages(ids []string) ([]model.Package, error) {
	pkgs, err := s.base.ReorderPackages(ids)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keyPackagesAll, keyPackagesActive, keySitePublic)
	return pkgs, nil
}

func (s *CachedStore) DeletePackage(id, deletedBy string) error {
	if err := s.base.DeletePackage(id, deletedBy); err != nil {
		return err
	}
	s.cache.Delete(keyPackagesAll, keyPackagesActive, keySitePublic, keyDashboardStats)
	return nil
}

// Testimonials

func (s *CachedStore) ListTestimonials(activeOnly bool) ([]model.Testimonial, error) {
	key := keyTestimonialsAll
	if activeOnly {
		key = keyTestimonialsActive
	}
	if v, ok := s.cache.Get(key); ok {
		return cloneTestimonials(v.([]model.Testimonial)), nil
	}
	items, err := s.base.ListTestimonials(activeOnly)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, cloneTestimonials(items), s.ttl)
	return items, nil
}

func (s *CachedStore) UpsertTestimonial(id string, input model.Testimonial) (*model.Testimonial, error) {
	item, err := s.base.UpsertTestimonial(id, input)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keyTestimonialsAll, keyTestimonialsActive, keySitePublic)
	return item, nil
}

func (s *CachedStore) ReorderTestimonials(ids []string) ([]model.Testimonial, error) {
	items, err := s.base.ReorderTestimonials(ids)
	if err != nil {
		return nil, err
	}
	s.cache.Delete(keyTestimonialsAll, keyTestimonialsActive, keySitePublic)
	return items, nil
}

func (s *CachedStore) DeleteTestimonial(id string) error {
	if err := s.base.DeleteTestimonial(id); err != nil {
		return err
	}
	s.cache.Delete(keyTestimonialsAll, keyTestimonialsActive, keySitePublic)
	return nil
}

// Public website snapshot

func (s *CachedStore) GetPublicSiteConfig() (*model.SiteConfig, error) {
	if v, ok := s.cache.Get(keySitePublic); ok {
		return cloneSiteConfig(v.(*model.SiteConfig)), nil
	}
	cfg, err := s.base.GetPublicSiteConfig()
	if err != nil {
		return nil, err
	}
	s.cache.Set(keySitePublic, cloneSiteConfig(cfg), s.ttl)
	return cfg, nil
}

// Bookings & dashboard stats

func bookingListKey(rangeFilter, statusFilter string) string {
	nq := model.NormalizeBookingQuery(model.BookingQuery{Range: rangeFilter, Status: statusFilter})
	return fmt.Sprintf("%slist:%s:%s", prefixBookings, nq.Range, nq.Status)
}

func bookingPageKey(q model.BookingQuery) string {
	masked := "0"
	if q.SearchMasked {
		masked = "1"
	}
	return fmt.Sprintf("%spage:%s:%s:%s:%s:%s:%s:%s:%s:%d:%d:%s",
		prefixBookings, q.Range, q.From, q.To, q.TripRange, q.TripFrom, q.TripTo, q.Status, masked, q.Page, q.PageSize, strings.ToLower(q.Search))
}

func cloneBookingPage(in *model.BookingPage) *model.BookingPage {
	if in == nil {
		return nil
	}
	cp := *in
	cp.Bookings = cloneBookings(in.Bookings)
	return &cp
}

func bookingByIDKey(id int64) string {
	return fmt.Sprintf("%sid:%d", prefixBookings, id)
}

func (s *CachedStore) CreateBooking(in model.BookingInput) (*model.Booking, error) {
	b, err := s.base.CreateBooking(in)
	if err != nil {
		return nil, err
	}
	s.cache.DeletePrefix(prefixBookings)
	s.cache.Delete(keyDashboardStats)
	return b, nil
}

func (s *CachedStore) ListBookings(rangeFilter, statusFilter string) ([]model.Booking, error) {
	key := bookingListKey(rangeFilter, statusFilter)
	if v, ok := s.cache.Get(key); ok {
		return cloneBookings(v.([]model.Booking)), nil
	}
	list, err := s.base.ListBookings(rangeFilter, statusFilter)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, cloneBookings(list), s.ttl)
	return list, nil
}

func (s *CachedStore) ListBookingsPage(query model.BookingQuery) (*model.BookingPage, error) {
	nq := model.NormalizeBookingQuery(query)
	// Minute/hour relative windows slide every second, so always serve fresh from SQLite.
	if nq.Range == "relative" {
		return s.base.ListBookingsPage(nq)
	}
	key := bookingPageKey(nq)
	if v, ok := s.cache.Get(key); ok {
		return cloneBookingPage(v.(*model.BookingPage)), nil
	}
	page, err := s.base.ListBookingsPage(nq)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, cloneBookingPage(page), s.ttl)
	return page, nil
}

func (s *CachedStore) GetBookingByID(id int64) (*model.Booking, error) {
	key := bookingByIDKey(id)
	if v, ok := s.cache.Get(key); ok {
		return cloneBooking(v.(*model.Booking)), nil
	}
	b, err := s.base.GetBookingByID(id)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, cloneBooking(b), s.ttl)
	return b, nil
}

func (s *CachedStore) UpdateBooking(id int64, status, note, author string) (*model.Booking, error) {
	b, err := s.base.UpdateBooking(id, status, note, author)
	if err != nil {
		return nil, err
	}
	s.cache.DeletePrefix(prefixBookings)
	s.cache.Delete(keyDashboardStats)
	return b, nil
}

func (s *CachedStore) UpdateBookingStatus(id int64, status string) (*model.Booking, error) {
	b, err := s.base.UpdateBookingStatus(id, status)
	if err != nil {
		return nil, err
	}
	s.cache.DeletePrefix(prefixBookings)
	s.cache.Delete(keyDashboardStats)
	return b, nil
}

func (s *CachedStore) DeleteBooking(id int64, deletedBy string) error {
	if err := s.base.DeleteBooking(id, deletedBy); err != nil {
		return err
	}
	s.cache.DeletePrefix(prefixBookings)
	s.cache.Delete(keyDashboardStats)
	return nil
}

func (s *CachedStore) GetDashboardStats() (*model.DashboardStats, error) {
	if v, ok := s.cache.Get(keyDashboardStats); ok {
		return cloneDashboardStats(v.(*model.DashboardStats)), nil
	}
	stats, err := s.base.GetDashboardStats()
	if err != nil {
		return nil, err
	}
	s.cache.Set(keyDashboardStats, cloneDashboardStats(stats), s.ttl)
	return stats, nil
}

// Deep copy helpers so callers can never mutate cached values in place.

func clonePhotos(src []model.Photo) []model.Photo {
	if src == nil {
		return nil
	}
	out := make([]model.Photo, len(src))
	copy(out, src)
	return out
}

func clonePackage(p model.Package) model.Package {
	if p.Pricing != nil {
		pricing := make([]model.PriceTier, len(p.Pricing))
		copy(pricing, p.Pricing)
		p.Pricing = pricing
	}
	if p.Highlights != nil {
		highlights := make([]string, len(p.Highlights))
		copy(highlights, p.Highlights)
		p.Highlights = highlights
	}
	if p.Exclusions != nil {
		exclusions := make([]string, len(p.Exclusions))
		copy(exclusions, p.Exclusions)
		p.Exclusions = exclusions
	}
	if p.Itinerary != nil {
		itinerary := make([]model.ItineraryDay, len(p.Itinerary))
		for i, day := range p.Itinerary {
			d := day
			if day.Stops != nil {
				stops := make([]model.ItineraryStop, len(day.Stops))
				copy(stops, day.Stops)
				d.Stops = stops
			}
			itinerary[i] = d
		}
		p.Itinerary = itinerary
	}
	return p
}

func clonePackages(src []model.Package) []model.Package {
	if src == nil {
		return nil
	}
	out := make([]model.Package, len(src))
	for i, p := range src {
		out[i] = clonePackage(p)
	}
	return out
}

func cloneTestimonials(src []model.Testimonial) []model.Testimonial {
	if src == nil {
		return nil
	}
	out := make([]model.Testimonial, len(src))
	copy(out, src)
	return out
}

func cloneSiteFeatures(src model.SiteFeatures) model.SiteFeatures {
	if src.PackageCategories != nil {
		cats := make([]model.PackageCategory, len(src.PackageCategories))
		copy(cats, src.PackageCategories)
		src.PackageCategories = cats
	}
	return src
}

func cloneSiteSections(src []model.SiteSection) []model.SiteSection {
	if src == nil {
		return nil
	}
	out := make([]model.SiteSection, len(src))
	copy(out, src)
	return out
}

func cloneSiteSettings(src *model.SiteSettings) *model.SiteSettings {
	if src == nil {
		return nil
	}
	cp := *src
	cp.Features = cloneSiteFeatures(src.Features)
	cp.Sections = cloneSiteSections(src.Sections)
	return &cp
}

func cloneSiteConfig(src *model.SiteConfig) *model.SiteConfig {
	if src == nil {
		return nil
	}
	cp := *src
	cp.Features = cloneSiteFeatures(src.Features)
	cp.Sections = cloneSiteSections(src.Sections)
	cp.Photos = clonePhotos(src.Photos)
	cp.Packages = clonePackages(src.Packages)
	cp.Testimonials = cloneTestimonials(src.Testimonials)
	return &cp
}

func cloneBookings(src []model.Booking) []model.Booking {
	if src == nil {
		return nil
	}
	out := make([]model.Booking, len(src))
	for i, b := range src {
		out[i] = *cloneBooking(&b)
	}
	return out
}

func cloneBooking(src *model.Booking) *model.Booking {
	if src == nil {
		return nil
	}
	cp := *src
	if src.Activities != nil {
		acts := make([]model.BookingActivity, len(src.Activities))
		copy(acts, src.Activities)
		cp.Activities = acts
	}
	return &cp
}

func cloneDashboardStats(src *model.DashboardStats) *model.DashboardStats {
	if src == nil {
		return nil
	}
	cp := *src
	return &cp
}
