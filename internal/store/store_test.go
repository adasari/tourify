package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"boat-tourism/internal/model"
)

type sampleProps struct {
	Host string
	Port int
}

func (p *sampleProps) Validate() error {
	errs := NewValidationErrors("sample")
	if strings.TrimSpace(p.Host) == "" {
		errs.Add("host", "must not be empty")
	}
	if p.Port <= 0 || p.Port > 65535 {
		errs.Addf("port", "must be between 1 and 65535, got %d", p.Port)
	}
	return errs.Err()
}

func TestNormalizeDriver(t *testing.T) {
	cases := map[string]string{
		"":                 DriverTurso,
		"local":            DriverSQLite,
		"sqlite":           DriverSQLite,
		"sqlite3":          DriverSQLite,
		"local-sqlite":     DriverSQLite,
		"turso":            DriverTurso,
		"turso-db":         DriverTurso,
		"libsql":           DriverTurso,
		"remote":           DriverTurso,
		"firestore":        DriverFirestore,
		"google-firestore": DriverFirestore,
		"firehose":         DriverFirestore,
		"google-firehose":  DriverFirestore,
		"gcp-firestore":    DriverFirestore,
	}
	for input, want := range cases {
		got, err := NormalizeDriver(input)
		if err != nil || got != want {
			t.Fatalf("NormalizeDriver(%q) = (%q, %v), want (%q, nil)", input, got, err, want)
		}
	}
	if _, err := NormalizeDriver("oracle"); err == nil {
		t.Fatalf("expected error for unsupported driver")
	}
}

func TestApplyOptionsAndValidationErrors(t *testing.T) {
	withHost := func(h string) Option[sampleProps] {
		return func(p *sampleProps) error { p.Host = h; return nil }
	}
	withPort := func(port int) Option[sampleProps] {
		return func(p *sampleProps) error { p.Port = port; return nil }
	}
	failingOpt := func() Option[sampleProps] {
		return func(p *sampleProps) error { return errors.New("bad option") }
	}

	got, err := ApplyOptions(sampleProps{}, nil, withHost("127.0.0.1"), withPort(8080))
	if err != nil || got.Host != "127.0.0.1" || got.Port != 8080 {
		t.Fatalf("ApplyOptions valid: got=%+v err=%v", got, err)
	}

	if _, err := ApplyOptions(sampleProps{}, failingOpt()); err == nil || !strings.Contains(err.Error(), "bad option") {
		t.Fatalf("expected option error, got %v", err)
	}

	_, err = ApplyOptions(sampleProps{}, withHost(""), withPort(-1))
	if err == nil {
		t.Fatalf("expected validation error")
	}
	var ve *ValidationErrors
	if !errors.As(err, &ve) || len(ve.Issues) != 2 {
		t.Fatalf("expected 2 ValidationErrors issues, got %T %v", err, err)
	}
	if !strings.Contains(err.Error(), "host") || !strings.Contains(err.Error(), "port") {
		t.Fatalf("expected both fields in error message: %v", err)
	}
}

func TestMatchesBookingQueryAndDashboardStats(t *testing.T) {
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	bookings := []model.Booking{
		{
			ID:            1,
			Reference:     "BT-1001",
			CustomerName:  "Ananya Rao",
			CustomerPhone: "+91 98765 00001",
			CustomerEmail: "ananya@example.com",
			PackageName:   "Sunset Cruise",
			TravelDate:    "2026-08-16",
			Status:        "pending",
			CreatedAt:     now.Add(-20 * time.Minute).Format(time.RFC3339),
		},
		{
			ID:            2,
			Reference:     "BT-1002",
			CustomerName:  "Ananya Rao",
			CustomerPhone: "+91 98765 00001",
			CustomerEmail: "ANANYA@EXAMPLE.COM",
			PackageName:   "Village Ride",
			TravelDate:    "2026-08-15",
			Status:        "confirmed",
			CreatedAt:     now.AddDate(0, 0, -40).Format(time.RFC3339),
		},
	}

	if !MatchesBookingQuery(bookings[0], model.BookingQuery{Range: "relative", LastValue: 30, LastUnit: "min", TripRange: "tomorrow"}, now) {
		t.Fatalf("expected booking 1 to match relative 30m + trip tomorrow")
	}
	if MatchesBookingQuery(bookings[0], model.BookingQuery{Range: "all", Search: "98765", SearchMasked: true}, now) {
		t.Fatalf("masked search must not match phone")
	}
	if !MatchesBookingQuery(bookings[0], model.BookingQuery{Range: "all", Search: "sunset", SearchMasked: true}, now) {
		t.Fatalf("masked search must match package name")
	}

	stats := ComputeDashboardStats(bookings, 3, now)
	if stats.TotalBookings != 2 || stats.Last30DaysBookings != 1 || stats.PendingBookings != 1 || stats.TotalCustomers != 1 || stats.ActivePackages != 3 {
		t.Fatalf("unexpected dashboard stats: %+v", stats)
	}
}
