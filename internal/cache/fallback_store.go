package cache

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync/atomic"

	"boat-tourism/internal/model"
)

type FallbackConfig struct {
	Enabled bool
	File    string
}

// FallbackStore sits outside the cache/DB layers and serves default site info from JSON
// only when the downstream lookup fails (e.g., cache is empty/disabled and the database fails).
// Because it wraps CachedStore rather than sitting inside it, fallback data is never written
// into the TTL cache, allowing instant recovery as soon as the database comes back.
type FallbackStore struct {
	next      BackingStore
	defaults  *model.SiteConfig
	filePath  string
	fallbacks atomic.Int64
}

func WrapWithFallback(next BackingStore, cfg FallbackConfig) (BackingStore, error) {
	if !cfg.Enabled {
		return next, nil
	}
	defaults, err := LoadDefaultSiteConfig(cfg.File)
	if err != nil {
		return nil, fmt.Errorf("load fallback json %q: %w", cfg.File, err)
	}
	return NewFallbackStore(next, defaults, cfg.File), nil
}

func NewFallbackStore(next BackingStore, defaults *model.SiteConfig, filePath string) *FallbackStore {
	return &FallbackStore{
		next:     next,
		defaults: cloneSiteConfig(defaults),
		filePath: filePath,
	}
}

func (s *FallbackStore) FallbackHits() int64 {
	return s.fallbacks.Load()
}

func (s *FallbackStore) FilePath() string {
	return s.filePath
}

func (s *FallbackStore) recordFallback(op string, err error) {
	s.fallbacks.Add(1)
	if err != nil {
		log.Printf("WARN: %s failed (%v); serving default JSON fallback from %s", op, err, s.filePath)
	}
}

// LoadDefaultSiteConfig reads and normalizes default site info from a JSON file such as site-config.json.
func LoadDefaultSiteConfig(path string) (*model.SiteConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	type rawPackage struct {
		ID             string               `json:"id"`
		Name           string               `json:"name"`
		PackageType    string               `json:"packageType"`
		Persons        int                  `json:"persons"`
		Duration       string               `json:"duration"`
		Timing         string               `json:"timing"`
		Summary        string               `json:"summary"`
		ReportingPoint string               `json:"reportingPoint"`
		ImportantNotes string               `json:"importantNotes"`
		Pricing        []model.PriceTier    `json:"pricing"`
		Highlights     []string             `json:"highlights"`
		Exclusions     []string             `json:"exclusions"`
		Itinerary      []model.ItineraryDay `json:"itinerary"`
		ImageID        string               `json:"imageId"`
		ImageURL       string               `json:"imageUrl"`
		Active         *bool                `json:"active"`
		SortOrder      int                  `json:"sortOrder"`
	}
	type rawTestimonial struct {
		ID        string `json:"id"`
		Quote     string `json:"quote"`
		Author    string `json:"author"`
		Meta      string `json:"meta"`
		Rating    *int   `json:"rating"`
		Active    *bool  `json:"active"`
		SortOrder int    `json:"sortOrder"`
	}
	type rawSiteConfig struct {
		Version      int                  `json:"version"`
		Demo         bool                 `json:"demo"`
		Business     model.Business       `json:"business"`
		Labels       *model.SiteLabels    `json:"labels"`
		Theme        *model.SiteTheme     `json:"theme"`
		Features     *model.SiteFeatures  `json:"features"`
		Sections     *[]model.SiteSection `json:"sections"`
		Photos       []model.Photo        `json:"photos"`
		Packages     []rawPackage         `json:"packages"`
		Testimonials []rawTestimonial     `json:"testimonials"`
	}

	defaultLabels := model.DefaultSiteLabels()
	defaultTheme := model.DefaultSiteTheme()
	defaultFeatures := model.DefaultSiteFeatures()
	defaultSections := model.DefaultSiteSections()
	var parsed rawSiteConfig
	parsed.Labels = &defaultLabels
	parsed.Theme = &defaultTheme
	parsed.Features = &defaultFeatures
	parsed.Sections = &defaultSections
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	if strings.TrimSpace(parsed.Business.LogoIcon) == "" {
		parsed.Business.LogoIcon = "boat"
	}

	version := parsed.Version
	if version <= 0 {
		version = 1
	}

	photos := make([]model.Photo, 0, len(parsed.Photos))
	for i, p := range parsed.Photos {
		if strings.TrimSpace(p.Folder) == "" {
			p.Folder = "home"
		}
		if p.SortOrder == 0 && i > 0 {
			p.SortOrder = i
		}
		photos = append(photos, p)
	}

	packages := make([]model.Package, 0, len(parsed.Packages))
	for i, rp := range parsed.Packages {
		active := true
		if rp.Active != nil {
			active = *rp.Active
		}
		pkgType := strings.TrimSpace(rp.PackageType)
		if pkgType == "" {
			pkgType = "sightseeing"
		}
		persons := rp.Persons
		if persons < 1 {
			persons = 1
		}
		pricing := rp.Pricing
		if pricing == nil {
			pricing = []model.PriceTier{}
		}
		highlights := rp.Highlights
		if highlights == nil {
			highlights = []string{}
		}
		exclusions := rp.Exclusions
		if exclusions == nil {
			exclusions = []string{}
		}
		itinerary := rp.Itinerary
		if itinerary == nil {
			itinerary = []model.ItineraryDay{}
		}
		for idx := range itinerary {
			if itinerary[idx].Stops == nil {
				itinerary[idx].Stops = []model.ItineraryStop{}
			}
		}
		sortOrder := rp.SortOrder
		if sortOrder == 0 && i > 0 {
			sortOrder = i
		}
		packages = append(packages, model.Package{
			ID:             rp.ID,
			Name:           rp.Name,
			PackageType:    pkgType,
			Persons:        persons,
			Duration:       rp.Duration,
			Timing:         rp.Timing,
			Summary:        rp.Summary,
			ReportingPoint: strings.TrimSpace(rp.ReportingPoint),
			ImportantNotes: strings.TrimSpace(rp.ImportantNotes),
			Pricing:        pricing,
			Highlights:     highlights,
			Exclusions:     exclusions,
			Itinerary:      itinerary,
			ImageID:        rp.ImageID,
			ImageURL:       rp.ImageURL,
			Active:         active,
			SortOrder:      sortOrder,
		})
	}

	testimonials := make([]model.Testimonial, 0, len(parsed.Testimonials))
	for i, rt := range parsed.Testimonials {
		id := strings.TrimSpace(rt.ID)
		if id == "" {
			id = fmt.Sprintf("review-%d", i+1)
		}
		active := true
		if rt.Active != nil {
			active = *rt.Active
		}
		rating := 5
		if rt.Rating != nil && *rt.Rating >= 0 && *rt.Rating <= 5 {
			rating = *rt.Rating
		}
		sortOrder := rt.SortOrder
		if sortOrder == 0 && i > 0 {
			sortOrder = i
		}
		testimonials = append(testimonials, model.Testimonial{
			ID:        id,
			Quote:     strings.TrimSpace(rt.Quote),
			Author:    strings.TrimSpace(rt.Author),
			Meta:      strings.TrimSpace(rt.Meta),
			Rating:    rating,
			Active:    active,
			SortOrder: sortOrder,
		})
	}

	labels := model.DefaultSiteLabels()
	if parsed.Labels != nil {
		labels = *parsed.Labels
	}
	theme := model.DefaultSiteTheme()
	if parsed.Theme != nil {
		theme = *parsed.Theme
	}
	features := model.DefaultSiteFeatures()
	if parsed.Features != nil {
		features = *parsed.Features
	}
	if len(features.PackageCategories) == 0 {
		features.PackageCategories = model.DefaultPackageCategories()
	}
	if features.BookingMaxGuests < 1 {
		features.BookingMaxGuests = 50
	}
	sections := model.DefaultSiteSections()
	if parsed.Sections != nil && len(*parsed.Sections) > 0 {
		sections = *parsed.Sections
	}

	return &model.SiteConfig{
		Version:      version,
		Demo:         parsed.Demo,
		Business:     parsed.Business,
		Labels:       labels,
		Theme:        theme,
		Features:     features,
		Sections:     sections,
		Photos:       photos,
		Packages:     packages,
		Testimonials: testimonials,
	}, nil
}

func (s *FallbackStore) defaultPackages(activeOnly bool) []model.Package {
	if !activeOnly {
		return clonePackages(s.defaults.Packages)
	}
	out := make([]model.Package, 0, len(s.defaults.Packages))
	for _, p := range s.defaults.Packages {
		if p.Active {
			out = append(out, clonePackage(p))
		}
	}
	if len(out) == 0 && len(s.defaults.Packages) > 0 {
		out = append(out, clonePackage(s.defaults.Packages[0]))
	}
	return out
}

func (s *FallbackStore) defaultTestimonials(activeOnly bool) []model.Testimonial {
	if !activeOnly {
		return cloneTestimonials(s.defaults.Testimonials)
	}
	out := make([]model.Testimonial, 0, len(s.defaults.Testimonials))
	for _, item := range s.defaults.Testimonials {
		if item.Active {
			out = append(out, item)
		}
	}
	return out
}

func (s *FallbackStore) defaultPublicSiteConfig() *model.SiteConfig {
	return &model.SiteConfig{
		Version:      s.defaults.Version,
		Demo:         s.defaults.Demo,
		Business:     s.defaults.Business,
		Labels:       s.defaults.Labels,
		Theme:        s.defaults.Theme,
		Features:     cloneSiteFeatures(s.defaults.Features),
		Sections:     cloneSiteSections(s.defaults.Sections),
		Photos:       clonePhotos(s.defaults.Photos),
		Packages:     s.defaultPackages(true),
		Testimonials: s.defaultTestimonials(true),
	}
}

// Public content reads fall back to default JSON when cache is empty and DB fails.

func (s *FallbackStore) GetPublicSiteConfig() (*model.SiteConfig, error) {
	if s.next != nil {
		cfg, err := s.next.GetPublicSiteConfig()
		if err == nil {
			return cfg, nil
		}
		s.recordFallback("GetPublicSiteConfig", err)
	} else {
		s.recordFallback("GetPublicSiteConfig", model.ErrStoreUnavailable)
	}
	return s.defaultPublicSiteConfig(), nil
}

func (s *FallbackStore) GetSettings() (*model.SiteSettings, error) {
	if s.next != nil {
		settings, err := s.next.GetSettings()
		if err == nil {
			return settings, nil
		}
		s.recordFallback("GetSettings", err)
	} else {
		s.recordFallback("GetSettings", model.ErrStoreUnavailable)
	}
	return &model.SiteSettings{
		Demo:     s.defaults.Demo,
		Business: s.defaults.Business,
		Labels:   s.defaults.Labels,
		Theme:    s.defaults.Theme,
		Features: cloneSiteFeatures(s.defaults.Features),
		Sections: cloneSiteSections(s.defaults.Sections),
	}, nil
}

func (s *FallbackStore) ListPhotos() ([]model.Photo, error) {
	if s.next != nil {
		photos, err := s.next.ListPhotos()
		if err == nil {
			return photos, nil
		}
		s.recordFallback("ListPhotos", err)
	} else {
		s.recordFallback("ListPhotos", model.ErrStoreUnavailable)
	}
	return clonePhotos(s.defaults.Photos), nil
}

func (s *FallbackStore) ListPackages(activeOnly bool) ([]model.Package, error) {
	if s.next != nil {
		pkgs, err := s.next.ListPackages(activeOnly)
		if err == nil {
			return pkgs, nil
		}
		s.recordFallback("ListPackages", err)
	} else {
		s.recordFallback("ListPackages", model.ErrStoreUnavailable)
	}
	return s.defaultPackages(activeOnly), nil
}

func (s *FallbackStore) ListTestimonials(activeOnly bool) ([]model.Testimonial, error) {
	if s.next != nil {
		items, err := s.next.ListTestimonials(activeOnly)
		if err == nil {
			return items, nil
		}
		s.recordFallback("ListTestimonials", err)
	} else {
		s.recordFallback("ListTestimonials", model.ErrStoreUnavailable)
	}
	return s.defaultTestimonials(activeOnly), nil
}

// Auth, sessions, mutations, and live bookings never fabricate fallback data.

func (s *FallbackStore) AuthenticateAdmin(username, password string) (*model.AdminUser, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.AuthenticateAdmin(username, password)
}

func (s *FallbackStore) ChangeAdminPassword(userID int64, currentPassword, newPassword string) error {
	if s.next == nil {
		return model.ErrStoreUnavailable
	}
	return s.next.ChangeAdminPassword(userID, currentPassword, newPassword)
}

func (s *FallbackStore) CreateSession(userID int64) (string, error) {
	if s.next == nil {
		return "", model.ErrStoreUnavailable
	}
	return s.next.CreateSession(userID)
}

func (s *FallbackStore) GetSessionUser(rawToken string) (*model.AdminUser, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.GetSessionUser(rawToken)
}

func (s *FallbackStore) DeleteSession(rawToken string) error {
	if s.next == nil {
		return model.ErrStoreUnavailable
	}
	return s.next.DeleteSession(rawToken)
}

func (s *FallbackStore) DeleteOtherSessions(userID int64, keepRawToken string) error {
	if s.next == nil {
		return model.ErrStoreUnavailable
	}
	return s.next.DeleteOtherSessions(userID, keepRawToken)
}

func (s *FallbackStore) UpdateSettings(payload model.SettingsPayload) (*model.SiteSettings, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.UpdateSettings(payload)
}

func (s *FallbackStore) AddPhoto(src, alt, folder, category string, enabled bool) (*model.Photo, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.AddPhoto(src, alt, folder, category, enabled)
}

func (s *FallbackStore) UpdatePhoto(id string, alt, folder, category *string, enabled *bool) (*model.Photo, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.UpdatePhoto(id, alt, folder, category, enabled)
}

func (s *FallbackStore) ReorderPhotos(ids []string) ([]model.Photo, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.ReorderPhotos(ids)
}

func (s *FallbackStore) DeletePhoto(id string) (*model.Photo, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.DeletePhoto(id)
}

func (s *FallbackStore) UpsertPackage(id string, input model.Package) (*model.Package, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.UpsertPackage(id, input)
}

func (s *FallbackStore) ReorderPackages(ids []string) ([]model.Package, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.ReorderPackages(ids)
}

func (s *FallbackStore) DeletePackage(id, deletedBy string) error {
	if s.next == nil {
		return model.ErrStoreUnavailable
	}
	return s.next.DeletePackage(id, deletedBy)
}

func (s *FallbackStore) UpsertTestimonial(id string, input model.Testimonial) (*model.Testimonial, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.UpsertTestimonial(id, input)
}

func (s *FallbackStore) ReorderTestimonials(ids []string) ([]model.Testimonial, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.ReorderTestimonials(ids)
}

func (s *FallbackStore) DeleteTestimonial(id string) error {
	if s.next == nil {
		return model.ErrStoreUnavailable
	}
	return s.next.DeleteTestimonial(id)
}

func (s *FallbackStore) CreateBooking(in model.BookingInput) (*model.Booking, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.CreateBooking(in)
}

func (s *FallbackStore) ListBookings(rangeFilter, statusFilter string) ([]model.Booking, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.ListBookings(rangeFilter, statusFilter)
}

func (s *FallbackStore) ListBookingsPage(query model.BookingQuery) (*model.BookingPage, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.ListBookingsPage(query)
}

func (s *FallbackStore) GetBookingByID(id int64) (*model.Booking, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.GetBookingByID(id)
}

func (s *FallbackStore) UpdateBooking(id int64, status, note, author string) (*model.Booking, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.UpdateBooking(id, status, note, author)
}

func (s *FallbackStore) UpdateBookingStatus(id int64, status string) (*model.Booking, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.UpdateBookingStatus(id, status)
}

func (s *FallbackStore) DeleteBooking(id int64, deletedBy string) error {
	if s.next == nil {
		return model.ErrStoreUnavailable
	}
	return s.next.DeleteBooking(id, deletedBy)
}

func (s *FallbackStore) GetDashboardStats() (*model.DashboardStats, error) {
	if s.next == nil {
		return nil, model.ErrStoreUnavailable
	}
	return s.next.GetDashboardStats()
}
