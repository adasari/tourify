package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxPhotos        = 24
	MaxPackages      = 12
	MaxTestimonials  = 50
	MaxPricingTiers  = 6
	MaxHighlights    = 10
	MaxExclusions    = 12
	MaxItineraryDays = 14
	MaxStopsPerDay   = 24
	MaxUploadBytes   = 12 * 1024 * 1024
)

var (
	idPattern            = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
	slugPattern          = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	panelPattern         = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}/[a-z0-9][a-z0-9-]{0,39}$`)
	hexColorPattern      = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	phoneChars           = regexp.MustCompile(`^\+?[\d ()-]+$`)
	phoneDigitCheck      = regexp.MustCompile(`^[1-9]\d{6,14}$`)
	emailPattern         = regexp.MustCompile(`^[^\s@?&#]+@[^\s@?&#]+\.[^\s@?&#]+$`)
	photoSrcPattern      = regexp.MustCompile(`^(assets/(home|packages|gallery|booking|contact)/images/[a-zA-Z0-9_.-]+\.(jpg|jpeg|png|webp)|uploads/[a-zA-Z0-9_.-]+\.(jpg|jpeg|png|webp))$`)
	logoLocalPattern     = regexp.MustCompile(`^(assets/[a-zA-Z0-9/_.-]+\.(jpg|jpeg|png|webp|svg)|uploads/[a-zA-Z0-9_.-]+\.(jpg|jpeg|png|webp))$`)
	mediaFilenamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]+\.(jpg|jpeg|png|webp)$`)
	datePattern          = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

	ValidFolders = map[string]bool{
		"home": true, "packages": true, "gallery": true, "booking": true, "contact": true,
	}
	ValidBookingStatuses = map[string]bool{
		"pending": true, "confirmed": true, "completed": true, "cancelled": true,
	}
	ValidPackageTypes = map[string]bool{
		"sightseeing": true, "accommodation": true, "private-charter": true,
	}
	ValidLogoIcons = map[string]bool{
		"boat": true, "sparkles": true, "flower": true, "calendar": true,
		"camera": true, "compass": true, "star": true, "heart": true,
	}
	ValidSectionTypes = map[string]bool{
		"hero": true, "packages": true, "gallery": true, "booking": true, "faq": true, "info": true, "contact": true,
	}
	DefaultPanelsByType = map[string]string{
		"hero":     "shared/hero",
		"packages": "boat/packages",
		"gallery":  "shared/gallery",
		"booking":  "boat/booking",
		"faq":      "shared/faq",
		"info":     "shared/info",
		"contact":  "shared/contact",
	}
)

const (
	MaxBookingGuestsCeiling = 5000
	MaxSectionConfigBytes   = 32 * 1024
)

var (
	ErrNotFound         = errors.New("not found")
	ErrConflict         = errors.New("conflict")
	ErrStoreUnavailable = errors.New("database is temporarily unavailable")
)

type Business struct {
	Name           string `json:"name"`
	Village        string `json:"village"`
	Region         string `json:"region"`
	Tagline        string `json:"tagline"`
	Description    string `json:"description"`
	Phone          string `json:"phone"`
	SecondaryPhone string `json:"secondaryPhone"`
	Email          string `json:"email"`
	Address        string `json:"address"`
	Hours          string `json:"hours"`
	MapURL         string `json:"mapUrl"`
	LogoIcon       string `json:"logoIcon,omitempty"`
	LogoURL        string `json:"logoUrl,omitempty"`
	ServiceNoun    string `json:"serviceNoun,omitempty"`
}

type SiteTheme struct {
	Preset      string `json:"preset,omitempty"`
	Primary     string `json:"primary"`
	PrimaryDark string `json:"primaryDark"`
	Header      string `json:"header"`
	Background  string `json:"background"`
	ButtonBg    string `json:"buttonBg"`
	Accent      string `json:"accent"`
	Ink         string `json:"ink"`
}

func DefaultSiteTheme() SiteTheme {
	return SiteTheme{
		Preset:      "river-green",
		Primary:     "#1d4a3f",
		PrimaryDark: "#12332a",
		Header:      "#143930",
		Background:  "#f9f8f3",
		ButtonBg:    "#f6eedb",
		Accent:      "#dff0ca",
		Ink:         "#162a23",
	}
}

type PackageCategory struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type SiteFeatures struct {
	ShowPricesInPackages bool              `json:"showPricesInPackages"`
	ShowPricesInBooking  bool              `json:"showPricesInBooking"`
	PriceHiddenText      string            `json:"priceHiddenText"`
	BookingDateLabel     string            `json:"bookingDateLabel"`
	BookingGuestsLabel   string            `json:"bookingGuestsLabel"`
	BookingMaxGuests     int               `json:"bookingMaxGuests"`
	BookingNotesHint     string            `json:"bookingNotesHint"`
	BookingSubmitLabel   string            `json:"bookingSubmitLabel"`
	BookingVenueEnabled  bool              `json:"bookingVenueEnabled"`
	BookingVenueLabel    string            `json:"bookingVenueLabel"`
	PackageCategories    []PackageCategory `json:"packageCategories"`
}

func DefaultPackageCategories() []PackageCategory {
	return []PackageCategory{
		{Value: "sightseeing", Label: "Sightseeing"},
		{Value: "accommodation", Label: "Accommodation"},
		{Value: "private-charter", Label: "Private Charter"},
	}
}

func DefaultSiteFeatures() SiteFeatures {
	return SiteFeatures{
		ShowPricesInPackages: true,
		ShowPricesInBooking:  true,
		PriceHiddenText:      "Custom quote on request",
		BookingDateLabel:     "Preferred date",
		BookingGuestsLabel:   "Guests",
		BookingMaxGuests:     50,
		BookingNotesHint:     "Pickup location, special requests, or questions…",
		BookingSubmitLabel:   "Request booking",
		BookingVenueEnabled:  false,
		BookingVenueLabel:    "Event venue / location",
		PackageCategories:    DefaultPackageCategories(),
	}
}

type SiteSection struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Panel     string         `json:"panel,omitempty"`
	Enabled   bool           `json:"enabled"`
	ShowInNav bool           `json:"showInNav"`
	NavLabel  string         `json:"navLabel"`
	Config    map[string]any `json:"config,omitempty"`
}

func DefaultPanelForType(secType string) string {
	if p, ok := DefaultPanelsByType[strings.ToLower(strings.TrimSpace(secType))]; ok {
		return p
	}
	return "shared/" + strings.ToLower(strings.TrimSpace(secType))
}

func DefaultSiteSections() []SiteSection {
	return []SiteSection{
		{ID: "home", Type: "hero", Panel: "shared/hero", Enabled: true, ShowInNav: true, NavLabel: "Home"},
		{ID: "packages", Type: "packages", Panel: "boat/packages", Enabled: true, ShowInNav: true, NavLabel: "Packages"},
		{ID: "gallery", Type: "gallery", Panel: "shared/gallery", Enabled: true, ShowInNav: true, NavLabel: "Photo gallery"},
		{ID: "booking", Type: "booking", Panel: "boat/booking", Enabled: true, ShowInNav: true, NavLabel: "Booking"},
		{ID: "contact", Type: "contact", Panel: "shared/contact", Enabled: true, ShowInNav: true, NavLabel: "Contact us"},
	}
}

type SiteSettings struct {
	Demo     bool          `json:"demo"`
	Business Business      `json:"business"`
	Labels   SiteLabels    `json:"labels"`
	Theme    SiteTheme     `json:"theme"`
	Features SiteFeatures  `json:"features"`
	Sections []SiteSection `json:"sections"`
}

type SiteLabels struct {
	BrandSubtitle     string `json:"brandSubtitle"`
	NavHome           string `json:"navHome"`
	NavPackages       string `json:"navPackages"`
	NavGallery        string `json:"navGallery"`
	NavBooking        string `json:"navBooking"`
	NavContact        string `json:"navContact"`
	HeaderCta         string `json:"headerCta"`
	HeroEyebrow       string `json:"heroEyebrow"`
	HeroCta           string `json:"heroCta"`
	HeroNote          string `json:"heroNote"`
	PackagesEyebrow   string `json:"packagesEyebrow"`
	PackagesTitle     string `json:"packagesTitle"`
	PackagesSubtitle  string `json:"packagesSubtitle"`
	GalleryEyebrow    string `json:"galleryEyebrow"`
	GalleryTitle      string `json:"galleryTitle"`
	BookingEyebrow    string `json:"bookingEyebrow"`
	BookingTitle      string `json:"bookingTitle"`
	BookingSubtitle   string `json:"bookingSubtitle"`
	ContactEyebrow    string `json:"contactEyebrow"`
	ContactTitle      string `json:"contactTitle"`
	ContactSubtitle   string `json:"contactSubtitle"`
	ContactCtaEyebrow string `json:"contactCtaEyebrow"`
	ContactCtaTitle   string `json:"contactCtaTitle"`
	FooterTagline     string `json:"footerTagline"`
}

func DefaultSiteLabels() SiteLabels {
	return SiteLabels{
		BrandSubtitle:     "VILLAGE BOAT EXPERIENCES",
		NavHome:           "Home",
		NavPackages:       "Packages",
		NavGallery:        "Photo gallery",
		NavBooking:        "Booking",
		NavContact:        "Contact us",
		HeaderCta:         "Plan your visit",
		HeroEyebrow:       "SMALL VILLAGE. BEAUTIFUL MOMENTS.",
		HeroCta:           "Find your little escape",
		HeroNote:          "A DIFFERENT PACE. A BETTER VIEW.",
		PackagesEyebrow:   "PICK YOUR KIND OF PERFECT",
		PackagesTitle:     "Your next little escape.",
		PackagesSubtitle:  "Browse our trips, pricing, and highlights.\nBook directly, explore full details, or contact us.",
		GalleryEyebrow:    "A FEW MOMENTS FROM THE WATER",
		GalleryTitle:      "Wish you were here?",
		BookingEyebrow:    "RESERVE YOUR BOAT TRIP",
		BookingTitle:      "Plan your visit & book.",
		BookingSubtitle:   "Choose a package, date, and group size. No advance payment needed — we confirm availability promptly.",
		ContactEyebrow:    "GET IN TOUCH",
		ContactTitle:      "Contact us.",
		ContactSubtitle:   "Questions about timings, large groups, or reaching the jetty? Reach our village desk directly.",
		ContactCtaEyebrow: "READY TO FLOAT?",
		ContactCtaTitle:   "Reserve your boat trip in under a minute.",
		FooterTagline:     "Made for slower days.",
	}
}

type SettingsPayload struct {
	Demo     *bool          `json:"demo,omitempty"`
	Business Business       `json:"business"`
	Labels   *SiteLabels    `json:"labels,omitempty"`
	Theme    *SiteTheme     `json:"theme,omitempty"`
	Features *SiteFeatures  `json:"features,omitempty"`
	Sections *[]SiteSection `json:"sections,omitempty"`
}

type Photo struct {
	ID        string `json:"id"`
	Src       string `json:"src"`
	Alt       string `json:"alt"`
	Folder    string `json:"folder"`
	Category  string `json:"category"`
	Enabled   bool   `json:"enabled"`
	SortOrder int    `json:"sortOrder,omitempty"`
}

// MediaAsset represents a binary uploaded image persisted in the database so
// local uploads/ directories can be treated as a rebuildable disk cache.
type MediaAsset struct {
	Filename    string
	ContentType string
	Data        []byte
	SizeBytes   int64
	CreatedAt   string
}

type Testimonial struct {
	ID        string `json:"id"`
	Quote     string `json:"quote"`
	Author    string `json:"author"`
	Meta      string `json:"meta"`
	Rating    int    `json:"rating"`
	Active    bool   `json:"active"`
	SortOrder int    `json:"sortOrder,omitempty"`
}

type PriceTier struct {
	Label string `json:"label"`
	Price string `json:"price"`
}

type ItineraryStop struct {
	Time   string `json:"time,omitempty"`
	Detail string `json:"detail"`
}

type ItineraryDay struct {
	Title      string          `json:"title"`
	Facilities string          `json:"facilities,omitempty"`
	Stops      []ItineraryStop `json:"stops"`
}

type Package struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	PackageType    string         `json:"packageType"`
	Persons        int            `json:"persons"`
	Duration       string         `json:"duration"`
	Timing         string         `json:"timing"`
	Summary        string         `json:"summary"`
	ReportingPoint string         `json:"reportingPoint,omitempty"`
	ImportantNotes string         `json:"importantNotes,omitempty"`
	Pricing        []PriceTier    `json:"pricing"`
	Highlights     []string       `json:"highlights"`
	Exclusions     []string       `json:"exclusions,omitempty"`
	Itinerary      []ItineraryDay `json:"itinerary,omitempty"`
	ImageID        string         `json:"imageId"`
	ImageURL       string         `json:"imageUrl,omitempty"`
	Active         bool           `json:"active"`
	SortOrder      int            `json:"sortOrder,omitempty"`
}

type SiteConfig struct {
	Version      int           `json:"version"`
	Demo         bool          `json:"demo"`
	Business     Business      `json:"business"`
	Labels       SiteLabels    `json:"labels"`
	Theme        SiteTheme     `json:"theme"`
	Features     SiteFeatures  `json:"features"`
	Sections     []SiteSection `json:"sections"`
	Photos       []Photo       `json:"photos"`
	Packages     []Package     `json:"packages"`
	Testimonials []Testimonial `json:"testimonials"`
}

type BookingActivity struct {
	ID             int64  `json:"id"`
	BookingID      int64  `json:"bookingId"`
	Author         string `json:"author"`
	PreviousStatus string `json:"previousStatus,omitempty"`
	NewStatus      string `json:"newStatus,omitempty"`
	Note           string `json:"note,omitempty"`
	CreatedAt      string `json:"createdAt"`
}

type Booking struct {
	ID              int64             `json:"id"`
	Reference       string            `json:"reference"`
	CustomerName    string            `json:"customerName"`
	CustomerPhone   string            `json:"customerPhone"`
	CustomerEmail   string            `json:"customerEmail"`
	PackageID       string            `json:"packageId"`
	PackageName     string            `json:"packageName"`
	TravelDate      string            `json:"travelDate"`
	Guests          int               `json:"guests"`
	Notes           string            `json:"notes"`
	Status          string            `json:"status"`
	CreatedAt       string            `json:"createdAt"`
	AdminNoteCount  int               `json:"adminNoteCount,omitempty"`
	LatestAdminNote string            `json:"latestAdminNote,omitempty"`
	Activities      []BookingActivity `json:"activities,omitempty"`
}

type AdminBookingView struct {
	ID              int64             `json:"id"`
	Reference       string            `json:"reference"`
	CustomerName    string            `json:"customerName"`
	CustomerPhone   string            `json:"customerPhone"`
	CustomerEmail   string            `json:"customerEmail"`
	PackageID       string            `json:"packageId"`
	PackageName     string            `json:"packageName"`
	TravelDate      string            `json:"travelDate"`
	Guests          int               `json:"guests"`
	Notes           string            `json:"notes"`
	Status          string            `json:"status"`
	CreatedAt       string            `json:"createdAt"`
	Masked          bool              `json:"masked"`
	AdminNoteCount  int               `json:"adminNoteCount"`
	LatestAdminNote string            `json:"latestAdminNote,omitempty"`
	Activities      []BookingActivity `json:"activities,omitempty"`
}

const (
	DefaultBookingPageSize = 20
	MaxBookingPageSize     = 100
	MaxRelativeLastValue   = 10000
	MaxAdminNoteLength     = 1000
)

type BookingQuery struct {
	Range        string
	LastValue    int
	LastUnit     string
	From         string
	To           string
	TripRange    string
	TripFrom     string
	TripTo       string
	Status       string
	Search       string
	SearchMasked bool
	Page         int
	PageSize     int
}

type BookingPage struct {
	Bookings   []Booking `json:"bookings"`
	Total      int       `json:"total"`
	Page       int       `json:"page"`
	PageSize   int       `json:"pageSize"`
	TotalPages int       `json:"totalPages"`
}

func NormalizeRelativeUnit(unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "min", "m", "minute", "minutes":
		return "min"
	case "hr", "h", "hour", "hours":
		return "hr"
	case "day", "d", "days":
		return "day"
	default:
		return "hr"
	}
}

func ParseFilterTimestamp(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339), true
		}
	}
	return "", false
}

func ParseFilterDate(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func NormalizeBookingQuery(q BookingQuery) BookingQuery {
	switch strings.ToLower(strings.TrimSpace(q.TripRange)) {
	case "today", "tomorrow", "week", "30d", "custom", "all":
		q.TripRange = strings.ToLower(strings.TrimSpace(q.TripRange))
	default:
		q.TripRange = "all"
	}
	if d, ok := ParseFilterDate(q.TripFrom); ok {
		q.TripFrom = d
	} else {
		q.TripFrom = ""
	}
	if d, ok := ParseFilterDate(q.TripTo); ok {
		q.TripTo = d
	} else {
		q.TripTo = ""
	}

	rawRange := strings.ToLower(strings.TrimSpace(q.Range))
	switch rawRange {
	case "today", "7d", "30d", "all", "relative", "custom":
		q.Range = rawRange
	default:
		if q.TripRange != "all" {
			q.Range = "all"
		} else {
			q.Range = "30d"
		}
	}
	if q.Range == "relative" {
		q.LastUnit = NormalizeRelativeUnit(q.LastUnit)
		if q.LastValue < 1 {
			q.LastValue = 1
		} else if q.LastValue > MaxRelativeLastValue {
			q.LastValue = MaxRelativeLastValue
		}
	} else {
		q.LastValue = 0
		q.LastUnit = ""
	}
	if ts, ok := ParseFilterTimestamp(q.From); ok {
		q.From = ts
	} else {
		q.From = ""
	}
	if ts, ok := ParseFilterTimestamp(q.To); ok {
		q.To = ts
	} else {
		q.To = ""
	}
	if q.Status == "" || q.Status == "all" || !ValidBookingStatuses[q.Status] {
		q.Status = "all"
	}
	q.Search = strings.TrimSpace(q.Search)
	if len(q.Search) > 120 {
		q.Search = q.Search[:120]
	}
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 {
		q.PageSize = DefaultBookingPageSize
	} else if q.PageSize > MaxBookingPageSize {
		q.PageSize = MaxBookingPageSize
	}
	return q
}

type BookingInput struct {
	CustomerName  string `json:"customerName"`
	CustomerPhone string `json:"customerPhone"`
	CustomerEmail string `json:"customerEmail"`
	PackageID     string `json:"packageId"`
	TravelDate    string `json:"travelDate"`
	Guests        int    `json:"guests"`
	Notes         string `json:"notes"`
}

type DashboardStats struct {
	TotalBookings      int `json:"totalBookings"`
	Last30DaysBookings int `json:"last30DaysBookings"`
	PendingBookings    int `json:"pendingBookings"`
	ActivePackages     int `json:"activePackages"`
	TotalCustomers     int `json:"totalCustomers"`
}

type AdminUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// AdminUserRecord is the persistence representation of an admin user.
// Password hashing, verification, and session lifecycle live in internal/auth.
type AdminUserRecord struct {
	ID           int64
	Username     string
	PasswordHash string
	CreatedAt    string
	UpdatedAt    string
}

// AdminSessionRecord is the persistence representation of a hashed admin session.
type AdminSessionRecord struct {
	TokenHash string
	UserID    int64
	CreatedAt string
	ExpiresAt string
}

func PhoneDigits(phone string) string {
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func requireText(value, label string, max int, optional bool) error {
	if utf8.RuneCountInString(value) > max {
		return fmt.Errorf("%s must be at most %d characters.", label, max)
	}
	if !optional && strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required.", label)
	}
	return nil
}

func ValidatePhone(value, label string, optional bool) (string, error) {
	trimmed := strings.TrimSpace(value)
	if err := requireText(trimmed, label, 35, optional); err != nil {
		return "", err
	}
	if trimmed == "" {
		return "", nil
	}
	if !phoneChars.MatchString(trimmed) || !phoneDigitCheck.MatchString(PhoneDigits(trimmed)) {
		return "", fmt.Errorf("%s must be a valid phone number with country code and 7–15 digits (for example +91 1234567890).", label)
	}
	return trimmed, nil
}

func ValidateEmail(value, label string, optional bool) (string, error) {
	trimmed := strings.TrimSpace(value)
	if err := requireText(trimmed, label, 254, optional); err != nil {
		return "", err
	}
	if trimmed == "" {
		return "", nil
	}
	if !emailPattern.MatchString(trimmed) {
		return "", fmt.Errorf("Enter a valid %s.", strings.ToLower(label))
	}
	return trimmed, nil
}

func ValidateBusiness(b *Business) error {
	b.Name = strings.TrimSpace(b.Name)
	b.Village = strings.TrimSpace(b.Village)
	b.Region = strings.TrimSpace(b.Region)
	b.Tagline = strings.TrimSpace(b.Tagline)
	b.Description = strings.TrimSpace(b.Description)
	b.Address = strings.TrimSpace(b.Address)
	b.Hours = strings.TrimSpace(b.Hours)
	b.MapURL = strings.TrimSpace(b.MapURL)
	b.LogoIcon = strings.ToLower(strings.TrimSpace(b.LogoIcon))
	b.LogoURL = strings.TrimSpace(b.LogoURL)
	b.ServiceNoun = strings.TrimSpace(b.ServiceNoun)

	for _, f := range []struct{ v, label string }{
		{b.Name, "Business name"},
		{b.Village, "Village"},
		{b.Region, "Region"},
		{b.Tagline, "Homepage headline"},
		{b.Address, "Office address"},
		{b.Hours, "Opening hours"},
	} {
		if err := requireText(f.v, f.label, 200, false); err != nil {
			return err
		}
	}
	if err := requireText(b.Description, "Introduction", 700, false); err != nil {
		return err
	}
	var err error
	if b.Phone, err = ValidatePhone(b.Phone, "Primary phone number", true); err != nil {
		return err
	}
	if b.SecondaryPhone, err = ValidatePhone(b.SecondaryPhone, "Secondary phone number", true); err != nil {
		return err
	}
	if b.Email, err = ValidateEmail(b.Email, "Email address", true); err != nil {
		return err
	}
	if err := requireText(b.MapURL, "Directions URL", 2000, true); err != nil {
		return err
	}
	if b.MapURL != "" {
		parsed, err := url.Parse(b.MapURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return errors.New("Directions must use a complete https:// URL without embedded credentials.")
		}
	}
	if b.LogoIcon == "" {
		b.LogoIcon = "boat"
	} else if !ValidLogoIcons[b.LogoIcon] {
		return errors.New("Choose a supported brand logo icon.")
	}
	if err := requireText(b.LogoURL, "Logo image URL", 2000, true); err != nil {
		return err
	}
	if b.LogoURL != "" && !logoLocalPattern.MatchString(b.LogoURL) {
		parsed, err := url.Parse(b.LogoURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return errors.New("Logo image must be an uploaded image, local asset, or https:// URL without embedded credentials.")
		}
	}
	if err := requireText(b.ServiceNoun, "Service label", 60, true); err != nil {
		return err
	}
	return nil
}

func validateHexColor(value, label, fallback string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback, nil
	}
	if !hexColorPattern.MatchString(trimmed) {
		return "", fmt.Errorf("%s must be a 6-digit hex color such as #1d4a3f.", label)
	}
	return strings.ToLower(trimmed), nil
}

func ValidateSiteTheme(t *SiteTheme) error {
	def := DefaultSiteTheme()
	t.Preset = strings.ToLower(strings.TrimSpace(t.Preset))
	if t.Preset == "" {
		t.Preset = def.Preset
	}
	if err := requireText(t.Preset, "Theme preset", 40, true); err != nil {
		return err
	}
	var err error
	if t.Primary, err = validateHexColor(t.Primary, "Primary color", def.Primary); err != nil {
		return err
	}
	if t.PrimaryDark, err = validateHexColor(t.PrimaryDark, "Dark primary color", def.PrimaryDark); err != nil {
		return err
	}
	if t.Header, err = validateHexColor(t.Header, "Header & panel color", def.Header); err != nil {
		return err
	}
	if t.Background, err = validateHexColor(t.Background, "Page background color", def.Background); err != nil {
		return err
	}
	if t.ButtonBg, err = validateHexColor(t.ButtonBg, "CTA button color", def.ButtonBg); err != nil {
		return err
	}
	if t.Accent, err = validateHexColor(t.Accent, "Accent highlight color", def.Accent); err != nil {
		return err
	}
	if t.Ink, err = validateHexColor(t.Ink, "Text ink color", def.Ink); err != nil {
		return err
	}
	return nil
}

func ValidateSiteFeatures(f *SiteFeatures) error {
	def := DefaultSiteFeatures()
	f.PriceHiddenText = strings.TrimSpace(f.PriceHiddenText)
	if f.PriceHiddenText == "" {
		f.PriceHiddenText = def.PriceHiddenText
	}
	f.BookingDateLabel = strings.TrimSpace(f.BookingDateLabel)
	if f.BookingDateLabel == "" {
		f.BookingDateLabel = def.BookingDateLabel
	}
	f.BookingGuestsLabel = strings.TrimSpace(f.BookingGuestsLabel)
	if f.BookingGuestsLabel == "" {
		f.BookingGuestsLabel = def.BookingGuestsLabel
	}
	f.BookingNotesHint = strings.TrimSpace(f.BookingNotesHint)
	if f.BookingNotesHint == "" {
		f.BookingNotesHint = def.BookingNotesHint
	}
	f.BookingSubmitLabel = strings.TrimSpace(f.BookingSubmitLabel)
	if f.BookingSubmitLabel == "" {
		f.BookingSubmitLabel = def.BookingSubmitLabel
	}
	f.BookingVenueLabel = strings.TrimSpace(f.BookingVenueLabel)
	if f.BookingVenueLabel == "" {
		f.BookingVenueLabel = def.BookingVenueLabel
	}
	if f.BookingMaxGuests == 0 {
		f.BookingMaxGuests = def.BookingMaxGuests
	}
	if f.BookingMaxGuests < 1 || f.BookingMaxGuests > MaxBookingGuestsCeiling {
		return fmt.Errorf("Maximum guests must be between 1 and %d.", MaxBookingGuestsCeiling)
	}
	for _, c := range []struct {
		v, label string
		max      int
	}{
		{f.PriceHiddenText, "Price hidden text", 80},
		{f.BookingDateLabel, "Booking date label", 50},
		{f.BookingGuestsLabel, "Booking guests label", 50},
		{f.BookingNotesHint, "Booking notes placeholder", 180},
		{f.BookingSubmitLabel, "Booking button label", 50},
		{f.BookingVenueLabel, "Booking venue label", 60},
	} {
		if err := requireText(c.v, c.label, c.max, false); err != nil {
			return err
		}
	}
	if len(f.PackageCategories) == 0 {
		f.PackageCategories = DefaultPackageCategories()
	}
	if len(f.PackageCategories) > 12 {
		return errors.New("Configure up to 12 package categories.")
	}
	seen := make(map[string]bool, len(f.PackageCategories))
	cleaned := make([]PackageCategory, 0, len(f.PackageCategories))
	for _, cat := range f.PackageCategories {
		val := strings.ToLower(strings.TrimSpace(cat.Value))
		lbl := strings.TrimSpace(cat.Label)
		if val == "" && lbl == "" {
			continue
		}
		if !slugPattern.MatchString(val) {
			return fmt.Errorf("Package category key %q must use lowercase letters, numbers, or hyphens.", cat.Value)
		}
		if seen[val] {
			return fmt.Errorf("Duplicate package category %q.", val)
		}
		seen[val] = true
		if err := requireText(lbl, "Package category label", 50, false); err != nil {
			return err
		}
		cleaned = append(cleaned, PackageCategory{Value: val, Label: lbl})
	}
	if len(cleaned) == 0 {
		return errors.New("Configure at least one package category.")
	}
	f.PackageCategories = cleaned
	return nil
}

func ValidateSiteSections(sections *[]SiteSection) error {
	if sections == nil || len(*sections) == 0 {
		def := DefaultSiteSections()
		*sections = def
		return nil
	}
	if len(*sections) > 16 {
		return errors.New("Configure up to 16 page sections.")
	}
	seen := make(map[string]bool, len(*sections))
	enabledCount := 0
	cleaned := make([]SiteSection, 0, len(*sections))
	for _, sec := range *sections {
		id := strings.ToLower(strings.TrimSpace(sec.ID))
		secType := strings.ToLower(strings.TrimSpace(sec.Type))
		panel := strings.ToLower(strings.TrimSpace(sec.Panel))
		navLabel := strings.TrimSpace(sec.NavLabel)
		if !slugPattern.MatchString(id) {
			return fmt.Errorf("Section ID %q must use lowercase letters, numbers, or hyphens.", sec.ID)
		}
		if seen[id] {
			return fmt.Errorf("Duplicate section ID %q.", id)
		}
		seen[id] = true
		if !ValidSectionTypes[secType] {
			return fmt.Errorf("Unsupported section type %q.", sec.Type)
		}
		if panel == "" {
			panel = DefaultPanelForType(secType)
		} else if !panelPattern.MatchString(panel) {
			return fmt.Errorf("Section panel %q must use category/panel format (for example boat/packages or shared/faq).", sec.Panel)
		}
		if err := requireText(navLabel, "Section menu label", 40, true); err != nil {
			return err
		}
		var cleanConfig map[string]any
		if len(sec.Config) > 0 {
			rawCfg, err := json.Marshal(sec.Config)
			if err != nil {
				return fmt.Errorf("Invalid config for section %q.", id)
			}
			if len(rawCfg) > MaxSectionConfigBytes {
				return fmt.Errorf("Config for section %q exceeds the maximum allowed size.", id)
			}
			cleanConfig = sec.Config
		}
		if sec.Enabled {
			enabledCount++
		}
		cleaned = append(cleaned, SiteSection{
			ID:        id,
			Type:      secType,
			Panel:     panel,
			Enabled:   sec.Enabled,
			ShowInNav: sec.ShowInNav,
			NavLabel:  navLabel,
			Config:    cleanConfig,
		})
	}
	if enabledCount == 0 {
		return errors.New("Keep at least one section enabled on the website.")
	}
	*sections = cleaned
	return nil
}

func ValidateSiteLabels(l *SiteLabels) error {
	l.BrandSubtitle = strings.TrimSpace(l.BrandSubtitle)
	l.NavHome = strings.TrimSpace(l.NavHome)
	l.NavPackages = strings.TrimSpace(l.NavPackages)
	l.NavGallery = strings.TrimSpace(l.NavGallery)
	l.NavBooking = strings.TrimSpace(l.NavBooking)
	l.NavContact = strings.TrimSpace(l.NavContact)
	l.HeaderCta = strings.TrimSpace(l.HeaderCta)
	l.HeroEyebrow = strings.TrimSpace(l.HeroEyebrow)
	l.HeroCta = strings.TrimSpace(l.HeroCta)
	l.HeroNote = strings.TrimSpace(l.HeroNote)
	l.PackagesEyebrow = strings.TrimSpace(l.PackagesEyebrow)
	l.PackagesTitle = strings.TrimSpace(l.PackagesTitle)
	l.PackagesSubtitle = strings.TrimSpace(l.PackagesSubtitle)
	l.GalleryEyebrow = strings.TrimSpace(l.GalleryEyebrow)
	l.GalleryTitle = strings.TrimSpace(l.GalleryTitle)
	l.BookingEyebrow = strings.TrimSpace(l.BookingEyebrow)
	l.BookingTitle = strings.TrimSpace(l.BookingTitle)
	l.BookingSubtitle = strings.TrimSpace(l.BookingSubtitle)
	l.ContactEyebrow = strings.TrimSpace(l.ContactEyebrow)
	l.ContactTitle = strings.TrimSpace(l.ContactTitle)
	l.ContactSubtitle = strings.TrimSpace(l.ContactSubtitle)
	l.ContactCtaEyebrow = strings.TrimSpace(l.ContactCtaEyebrow)
	l.ContactCtaTitle = strings.TrimSpace(l.ContactCtaTitle)
	l.FooterTagline = strings.TrimSpace(l.FooterTagline)

	checks := []struct {
		v        string
		label    string
		max      int
		optional bool
	}{
		{l.BrandSubtitle, "Brand subtitle", 60, true},
		{l.NavHome, "Home menu label", 40, false},
		{l.NavPackages, "Packages menu label", 40, false},
		{l.NavGallery, "Gallery menu label", 40, false},
		{l.NavBooking, "Booking menu label", 40, false},
		{l.NavContact, "Contact menu label", 40, false},
		{l.HeaderCta, "Header button label", 45, false},
		{l.HeroEyebrow, "Hero eyebrow", 80, true},
		{l.HeroCta, "Hero button label", 60, false},
		{l.HeroNote, "Hero caption", 80, true},
		{l.PackagesEyebrow, "Packages eyebrow", 80, true},
		{l.PackagesTitle, "Packages section title", 120, false},
		{l.PackagesSubtitle, "Packages subtitle", 260, true},
		{l.GalleryEyebrow, "Gallery eyebrow", 80, true},
		{l.GalleryTitle, "Gallery section title", 120, false},
		{l.BookingEyebrow, "Booking eyebrow", 80, true},
		{l.BookingTitle, "Booking section title", 120, false},
		{l.BookingSubtitle, "Booking subtitle", 260, true},
		{l.ContactEyebrow, "Contact eyebrow", 80, true},
		{l.ContactTitle, "Contact section title", 120, false},
		{l.ContactSubtitle, "Contact subtitle", 260, true},
		{l.ContactCtaEyebrow, "Contact callout eyebrow", 80, true},
		{l.ContactCtaTitle, "Contact callout title", 140, false},
		{l.FooterTagline, "Footer tagline", 100, true},
	}
	for _, c := range checks {
		if err := requireText(c.v, c.label, c.max, c.optional); err != nil {
			return err
		}
	}
	return nil
}

func ValidatePhoto(p *Photo) error {
	p.ID = strings.TrimSpace(p.ID)
	p.Src = strings.TrimSpace(p.Src)
	p.Alt = strings.TrimSpace(p.Alt)
	p.Folder = strings.TrimSpace(p.Folder)
	p.Category = strings.TrimSpace(p.Category)
	if !idPattern.MatchString(p.ID) {
		return errors.New("Photo IDs must contain only letters, numbers, hyphens, or underscores.")
	}
	if !photoSrcPattern.MatchString(p.Src) {
		return errors.New("Photos must be valid local JPG, PNG, or WebP images.")
	}
	if !ValidFolders[p.Folder] {
		return errors.New("Choose Home, Packages, Gallery, Booking, or Contact as the photo folder.")
	}
	if strings.HasPrefix(p.Src, "assets/") && !strings.HasPrefix(p.Src, "assets/"+p.Folder+"/images/") {
		return errors.New("Each bundled photo path must match its section folder.")
	}
	if err := requireText(p.Category, "Photo label", 40, true); err != nil {
		return err
	}
	return requireText(p.Alt, "Photo description", 300, false)
}

const MediaPreviewPrefix = "preview_"

func ValidateMediaFilename(name string) (string, error) {
	cleaned := strings.TrimSpace(name)
	if cleaned == "" || strings.HasPrefix(cleaned, ".") || strings.Contains(cleaned, "..") || strings.ContainsAny(cleaned, `/\`) {
		return "", errors.New("Invalid media filename.")
	}
	if !mediaFilenamePattern.MatchString(cleaned) {
		return "", errors.New("Invalid media filename.")
	}
	return cleaned, nil
}

func IsPreviewMediaFilename(name string) bool {
	return strings.HasPrefix(strings.TrimSpace(name), MediaPreviewPrefix)
}

func PreviewMediaFilename(name string) (string, error) {
	cleaned, err := ValidateMediaFilename(name)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(cleaned, MediaPreviewPrefix) {
		return "", errors.New("Media filename is already a preview.")
	}
	return ValidateMediaFilename(MediaPreviewPrefix + cleaned)
}

func ContentTypeForMediaFilename(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp"
	default:
		return ""
	}
}

func ValidateMediaAsset(asset MediaAsset) (MediaAsset, error) {
	name, err := ValidateMediaFilename(asset.Filename)
	if err != nil {
		return MediaAsset{}, err
	}
	if len(asset.Data) == 0 {
		return MediaAsset{}, errors.New("Media asset data is empty.")
	}
	if len(asset.Data) > MaxUploadBytes {
		return MediaAsset{}, fmt.Errorf("Media asset exceeds the %d MB limit.", MaxUploadBytes/(1024*1024))
	}
	ct := strings.ToLower(strings.TrimSpace(asset.ContentType))
	if ct == "" {
		ct = ContentTypeForMediaFilename(name)
	}
	switch ct {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return MediaAsset{}, errors.New("Unsupported media content type.")
	}
	asset.Filename = name
	asset.ContentType = ct
	asset.SizeBytes = int64(len(asset.Data))
	return asset, nil
}

func ValidateTestimonial(t *Testimonial) error {
	t.ID = strings.TrimSpace(t.ID)
	t.Quote = strings.TrimSpace(t.Quote)
	t.Author = strings.TrimSpace(t.Author)
	t.Meta = strings.TrimSpace(t.Meta)
	if !idPattern.MatchString(t.ID) {
		return errors.New("Testimonial IDs must contain only letters, numbers, hyphens, or underscores.")
	}
	if t.Rating < 0 || t.Rating > 5 {
		return errors.New("Testimonial rating must be between 0 and 5.")
	}
	if err := requireText(t.Quote, "Testimonial quote", 180, false); err != nil {
		return err
	}
	if err := requireText(t.Author, "Guest name", 60, true); err != nil {
		return err
	}
	return requireText(t.Meta, "Trip or city", 60, true)
}

func ValidatePackage(pkg *Package, photoIDs map[string]bool) error {
	return ValidatePackageWithFeatures(pkg, photoIDs, DefaultSiteFeatures())
}

func ValidatePackageWithFeatures(pkg *Package, photoIDs map[string]bool, features SiteFeatures) error {
	allowedTypes := make(map[string]bool)
	defaultType := "sightseeing"
	if len(features.PackageCategories) > 0 {
		defaultType = features.PackageCategories[0].Value
		for _, cat := range features.PackageCategories {
			if cat.Value != "" {
				allowedTypes[strings.ToLower(cat.Value)] = true
			}
		}
	} else {
		for k := range ValidPackageTypes {
			allowedTypes[k] = true
		}
	}
	maxPersons := features.BookingMaxGuests
	if maxPersons < 50 {
		maxPersons = 50
	}
	if maxPersons > MaxBookingGuestsCeiling {
		maxPersons = MaxBookingGuestsCeiling
	}

	pkg.ID = strings.TrimSpace(pkg.ID)
	pkg.Name = strings.TrimSpace(pkg.Name)
	pkg.PackageType = strings.ToLower(strings.TrimSpace(pkg.PackageType))
	if pkg.PackageType == "" {
		pkg.PackageType = defaultType
	}
	if pkg.Persons == 0 {
		pkg.Persons = 1
	}
	pkg.Duration = strings.TrimSpace(pkg.Duration)
	pkg.Timing = strings.TrimSpace(pkg.Timing)
	pkg.Summary = strings.TrimSpace(pkg.Summary)
	pkg.ReportingPoint = strings.TrimSpace(pkg.ReportingPoint)
	pkg.ImportantNotes = strings.TrimSpace(pkg.ImportantNotes)
	pkg.ImageID = strings.TrimSpace(pkg.ImageID)
	pkg.ImageURL = strings.TrimSpace(pkg.ImageURL)

	if !idPattern.MatchString(pkg.ID) {
		return errors.New("Package IDs must contain only letters, numbers, hyphens, or underscores.")
	}
	if !allowedTypes[pkg.PackageType] && !slugPattern.MatchString(pkg.PackageType) {
		return errors.New("Choose a valid package category.")
	}
	if len(allowedTypes) > 0 && !allowedTypes[pkg.PackageType] {
		return fmt.Errorf("Package category %q is not in the configured package categories.", pkg.PackageType)
	}
	if pkg.Persons < 1 || pkg.Persons > maxPersons {
		return fmt.Errorf("Capacity must be between 1 and %d.", maxPersons)
	}
	if err := requireText(pkg.Name, "Package name", 120, false); err != nil {
		return err
	}
	if err := requireText(pkg.Duration, "Package duration", 120, false); err != nil {
		return err
	}
	if err := requireText(pkg.Timing, "Timing", 120, true); err != nil {
		return err
	}
	if err := requireText(pkg.Summary, "Summary", 240, true); err != nil {
		return err
	}
	if err := requireText(pkg.ReportingPoint, "Reporting point", 260, true); err != nil {
		return err
	}
	if err := requireText(pkg.ImportantNotes, "Important notes", 600, true); err != nil {
		return err
	}
	if err := requireText(pkg.ImageURL, "Image URL", 2000, true); err != nil {
		return err
	}
	if pkg.ImageURL != "" {
		parsed, err := url.Parse(pkg.ImageURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return errors.New("Image URL must be a valid https:// URL without embedded credentials.")
		}
	}
	if len(pkg.Pricing) > MaxPricingTiers {
		return fmt.Errorf("Add up to %d pricing tiers.", MaxPricingTiers)
	}
	cleanedPricing := make([]PriceTier, 0, len(pkg.Pricing))
	for _, tier := range pkg.Pricing {
		label := strings.TrimSpace(tier.Label)
		price := strings.TrimSpace(tier.Price)
		if label == "" && price == "" {
			continue
		}
		if err := requireText(label, "Price label", 60, false); err != nil {
			return err
		}
		if err := requireText(price, "Price amount", 40, false); err != nil {
			return err
		}
		cleanedPricing = append(cleanedPricing, PriceTier{Label: label, Price: price})
	}
	pkg.Pricing = cleanedPricing

	if len(pkg.Highlights) > MaxHighlights {
		return fmt.Errorf("Add up to %d inclusions.", MaxHighlights)
	}
	cleanedHighlights := make([]string, 0, len(pkg.Highlights))
	for _, h := range pkg.Highlights {
		clean := strings.TrimSpace(h)
		if clean == "" {
			continue
		}
		if err := requireText(clean, "Inclusion", 160, false); err != nil {
			return err
		}
		cleanedHighlights = append(cleanedHighlights, clean)
	}
	pkg.Highlights = cleanedHighlights

	if len(pkg.Exclusions) > MaxExclusions {
		return fmt.Errorf("Add up to %d exclusions.", MaxExclusions)
	}
	cleanedExclusions := make([]string, 0, len(pkg.Exclusions))
	for _, ex := range pkg.Exclusions {
		clean := strings.TrimSpace(ex)
		if clean == "" {
			continue
		}
		if err := requireText(clean, "Exclusion", 160, false); err != nil {
			return err
		}
		cleanedExclusions = append(cleanedExclusions, clean)
	}
	pkg.Exclusions = cleanedExclusions

	if len(pkg.Itinerary) > MaxItineraryDays {
		return fmt.Errorf("Add up to %d itinerary days.", MaxItineraryDays)
	}
	cleanedItinerary := make([]ItineraryDay, 0, len(pkg.Itinerary))
	for dayIdx, day := range pkg.Itinerary {
		title := strings.TrimSpace(day.Title)
		facilities := strings.TrimSpace(day.Facilities)
		if len(day.Stops) > MaxStopsPerDay {
			return fmt.Errorf("Add up to %d stops for Day %d.", MaxStopsPerDay, dayIdx+1)
		}
		cleanedStops := make([]ItineraryStop, 0, len(day.Stops))
		for _, stop := range day.Stops {
			stopTime := strings.TrimSpace(stop.Time)
			stopDetail := strings.TrimSpace(stop.Detail)
			if stopTime == "" && stopDetail == "" {
				continue
			}
			if err := requireText(stopTime, fmt.Sprintf("Day %d stop time", dayIdx+1), 45, true); err != nil {
				return err
			}
			if err := requireText(stopDetail, fmt.Sprintf("Day %d stop detail", dayIdx+1), 320, false); err != nil {
				return err
			}
			cleanedStops = append(cleanedStops, ItineraryStop{Time: stopTime, Detail: stopDetail})
		}
		if title == "" && facilities == "" && len(cleanedStops) == 0 {
			continue
		}
		if err := requireText(title, fmt.Sprintf("Day %d title", dayIdx+1), 120, false); err != nil {
			return err
		}
		if err := requireText(facilities, fmt.Sprintf("Day %d facilities", dayIdx+1), 300, true); err != nil {
			return err
		}
		if len(cleanedStops) == 0 && facilities == "" {
			return fmt.Errorf("Add at least one schedule stop or facility note for Day %d.", dayIdx+1)
		}
		cleanedItinerary = append(cleanedItinerary, ItineraryDay{
			Title:      title,
			Facilities: facilities,
			Stops:      cleanedStops,
		})
	}
	pkg.Itinerary = cleanedItinerary

	if photoIDs != nil && !photoIDs[pkg.ImageID] {
		return fmt.Errorf("Choose an existing photo for %q.", pkg.Name)
	}
	return nil
}

func ValidateBookingInput(in *BookingInput) error {
	return ValidateBookingInputWithMax(in, 50)
}

func ValidateBookingInputWithMax(in *BookingInput, maxGuests int) error {
	if maxGuests < 1 || maxGuests > MaxBookingGuestsCeiling {
		maxGuests = 50
	}
	in.CustomerName = strings.TrimSpace(in.CustomerName)
	in.Notes = strings.TrimSpace(in.Notes)
	in.PackageID = strings.TrimSpace(in.PackageID)
	in.TravelDate = strings.TrimSpace(in.TravelDate)

	if err := requireText(in.CustomerName, "Full name", 100, false); err != nil {
		return err
	}
	var err error
	if in.CustomerPhone, err = ValidatePhone(in.CustomerPhone, "Phone number", false); err != nil {
		return err
	}
	if in.CustomerEmail, err = ValidateEmail(in.CustomerEmail, "Email address", true); err != nil {
		return err
	}
	if !datePattern.MatchString(in.TravelDate) {
		return errors.New("Choose a valid date (YYYY-MM-DD).")
	}
	if _, err := time.Parse("2006-01-02", in.TravelDate); err != nil {
		return errors.New("Choose a valid calendar date.")
	}
	if in.Guests < 1 || in.Guests > maxGuests {
		return fmt.Errorf("Number of guests must be between 1 and %d.", maxGuests)
	}
	if in.PackageID == "" {
		in.PackageID = "help"
	} else if in.PackageID != "help" && !idPattern.MatchString(in.PackageID) {
		return errors.New("Choose a valid package.")
	}
	return requireText(in.Notes, "Notes", 1500, true)
}
