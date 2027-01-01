package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"boat-tourism/internal/model"
)

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// NowISO returns the current UTC timestamp formatted as RFC3339.
func NowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// SlugID creates a URL-safe unique identifier from text with a random hex suffix.
func SlugID(text, prefix string) string {
	base := nonSlug.ReplaceAllString(strings.ToLower(strings.TrimSpace(text)), "-")
	base = strings.Trim(base, "-")
	if len(base) > 48 {
		base = base[:48]
	}
	if base == "" {
		base = prefix
	}
	buf := make([]byte, 3)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("%s-%s", base, hex.EncodeToString(buf))
}

// BookingReference generates a human-readable booking reference such as RR-20260412-AB12.
func BookingReference() string {
	buf := make([]byte, 2)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("RR-%s-%s", time.Now().UTC().Format("20060102"), strings.ToUpper(hex.EncodeToString(buf)))
}

// LoadSeedConfig reads and normalizes initial seed data from a site-config JSON file.
func LoadSeedConfig(seedConfigPath string) (*model.SiteConfig, error) {
	raw, err := os.ReadFile(seedConfigPath)
	if err != nil {
		return nil, fmt.Errorf("read seed config: %w", err)
	}
	var seed model.SiteConfig
	seed.Labels = model.DefaultSiteLabels()
	seed.Theme = model.DefaultSiteTheme()
	seed.Features = model.DefaultSiteFeatures()
	seed.Sections = model.DefaultSiteSections()
	if err := json.Unmarshal(raw, &seed); err != nil {
		return nil, fmt.Errorf("parse seed config: %w", err)
	}
	if strings.TrimSpace(seed.Business.LogoIcon) == "" {
		seed.Business.LogoIcon = "boat"
	}
	if len(seed.Features.PackageCategories) == 0 {
		seed.Features.PackageCategories = model.DefaultPackageCategories()
	}
	if seed.Features.BookingMaxGuests < 1 {
		seed.Features.BookingMaxGuests = 50
	}
	if len(seed.Sections) == 0 {
		seed.Sections = model.DefaultSiteSections()
	}
	for i := range seed.Sections {
		if strings.TrimSpace(seed.Sections[i].Panel) == "" {
			seed.Sections[i].Panel = model.DefaultPanelForType(seed.Sections[i].Type)
		}
	}
	return &seed, nil
}

// MatchesBookingQuery evaluates whether a non-deleted booking matches a normalized BookingQuery.
// Non-SQL backends (such as Firestore) use this to maintain exact parity with SQL query filters.
func MatchesBookingQuery(b model.Booking, q model.BookingQuery, now time.Time) bool {
	now = now.UTC()

	switch q.Range {
	case "today":
		from := q.From
		if from == "" {
			from = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
		}
		if b.CreatedAt < from {
			return false
		}
		if q.To != "" && b.CreatedAt > q.To {
			return false
		}
	case "7d":
		cutoff := now.Add(-7 * 24 * time.Hour).Format(time.RFC3339)
		if b.CreatedAt < cutoff {
			return false
		}
	case "relative":
		var dur time.Duration
		switch q.LastUnit {
		case "min":
			dur = time.Duration(q.LastValue) * time.Minute
		case "day":
			dur = time.Duration(q.LastValue) * 24 * time.Hour
		default:
			dur = time.Duration(q.LastValue) * time.Hour
		}
		cutoff := now.Add(-dur).Format(time.RFC3339)
		if b.CreatedAt < cutoff {
			return false
		}
	case "custom":
		if q.From != "" && b.CreatedAt < q.From {
			return false
		}
		if q.To != "" && b.CreatedAt > q.To {
			return false
		}
	case "all":
		// no booking-time filter
	default:
		cutoff := now.Add(-30 * 24 * time.Hour).Format(time.RFC3339)
		if b.CreatedAt < cutoff {
			return false
		}
	}

	todayDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch q.TripRange {
	case "today":
		d := q.TripFrom
		if d == "" {
			d = todayDate.Format("2006-01-02")
		}
		if b.TravelDate != d {
			return false
		}
	case "tomorrow":
		d := q.TripFrom
		if d == "" {
			d = todayDate.AddDate(0, 0, 1).Format("2006-01-02")
		}
		if b.TravelDate != d {
			return false
		}
	case "week":
		fromDate := q.TripFrom
		toDate := q.TripTo
		if fromDate == "" {
			fromDate = todayDate.Format("2006-01-02")
		}
		if toDate == "" {
			toDate = todayDate.AddDate(0, 0, 6).Format("2006-01-02")
		}
		if b.TravelDate < fromDate || b.TravelDate > toDate {
			return false
		}
	case "30d":
		fromDate := q.TripFrom
		toDate := q.TripTo
		if fromDate == "" {
			fromDate = todayDate.Format("2006-01-02")
		}
		if toDate == "" {
			toDate = todayDate.AddDate(0, 0, 29).Format("2006-01-02")
		}
		if b.TravelDate < fromDate || b.TravelDate > toDate {
			return false
		}
	case "custom":
		if q.TripFrom != "" && b.TravelDate < q.TripFrom {
			return false
		}
		if q.TripTo != "" && b.TravelDate > q.TripTo {
			return false
		}
	}

	if q.Status != "" && q.Status != "all" && model.ValidBookingStatuses[q.Status] {
		if b.Status != q.Status {
			return false
		}
	}

	if q.Search != "" {
		needle := strings.ToLower(q.Search)
		matched := strings.Contains(strings.ToLower(b.Reference), needle) ||
			strings.Contains(strings.ToLower(b.PackageName), needle) ||
			strings.Contains(strings.ToLower(b.TravelDate), needle) ||
			strings.Contains(strings.ToLower(b.Status), needle)
		if !matched && !q.SearchMasked {
			matched = strings.Contains(strings.ToLower(b.CustomerName), needle) ||
				strings.Contains(strings.ToLower(b.CustomerPhone), needle) ||
				strings.Contains(strings.ToLower(b.CustomerEmail), needle)
		}
		if !matched {
			return false
		}
	}

	return true
}

// ComputeDashboardStats computes summary counters from active (non-deleted) bookings and active package count.
func ComputeDashboardStats(bookings []model.Booking, activePackages int, now time.Time) *model.DashboardStats {
	cutoff30d := now.UTC().Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	stats := &model.DashboardStats{
		TotalBookings:  len(bookings),
		ActivePackages: activePackages,
	}
	customers := make(map[string]struct{}, len(bookings))
	phoneClean := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
	for _, b := range bookings {
		if b.CreatedAt >= cutoff30d {
			stats.Last30DaysBookings++
		}
		if b.Status == "pending" {
			stats.PendingBookings++
		}
		email := strings.ToLower(strings.TrimSpace(b.CustomerEmail))
		if email != "" {
			customers[email] = struct{}{}
		} else {
			customers[phoneClean.Replace(strings.TrimSpace(b.CustomerPhone))] = struct{}{}
		}
	}
	stats.TotalCustomers = len(customers)
	return stats
}
