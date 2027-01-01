package store

import (
	"errors"
	"fmt"
	"strings"

	"boat-tourism/internal/model"
)

const (
	DriverSQLite    = "sqlite"
	DriverTurso     = "turso"
	DriverFirestore = "firestore"

	DefaultDriver = DriverTurso
)

var (
	// ErrUnknownDriver indicates an unrecognized storage driver name.
	ErrUnknownDriver = errors.New("unknown store driver")
	// ErrValidation indicates one or more invalid configuration properties for a store implementation.
	ErrValidation = errors.New("invalid store configuration")
)

// Info describes an active Store implementation safely (never containing raw secrets)
// for startup logging and diagnostics.
type Info struct {
	Driver      string
	DisplayName string
	Remote      bool
	Target      string
	AuthSummary string
}

// AdminRepository defines the pure persistence primitives for admin users and
// hashed session records. Password hashing, verification, token generation, and
// session expiration policy live in internal/auth.Service so no store backend
// duplicates authentication business logic.
type AdminRepository interface {
	GetAdminUserByUsername(username string) (*model.AdminUserRecord, error)
	GetAdminUserByID(id int64) (*model.AdminUserRecord, error)
	GetFirstAdminUser() (*model.AdminUserRecord, error)
	CreateAdminUser(username, passwordHash, createdAt string) (*model.AdminUserRecord, error)
	UpdateAdminPasswordHash(userID int64, passwordHash, updatedAt string) error

	CreateAdminSession(session model.AdminSessionRecord) error
	GetAdminSession(tokenHash string) (*model.AdminSessionRecord, error)
	DeleteAdminSession(tokenHash string) error
	DeleteExpiredAdminSessions(nowISO string) error
	DeleteOtherAdminSessions(userID int64, keepTokenHash string) error
}

// Store is the persistence contract implemented by every data store backend
// (local SQLite, Turso/libSQL, Google Cloud Firestore, etc.).
type Store interface {
	Info() Info
	Close() error

	AdminRepository

	GetSettings() (*model.SiteSettings, error)
	UpdateSettings(payload model.SettingsPayload) (*model.SiteSettings, error)

	ListPhotos() ([]model.Photo, error)
	AddPhoto(src, alt, folder, category string, enabled bool) (*model.Photo, error)
	UpdatePhoto(id string, alt, folder, category *string, enabled *bool) (*model.Photo, error)
	ReorderPhotos(ids []string) ([]model.Photo, error)
	DeletePhoto(id string) (*model.Photo, error)

	SaveMediaAsset(asset model.MediaAsset) error
	GetMediaAsset(filename string) (*model.MediaAsset, error)
	DeleteMediaAsset(filename string) error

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

// NormalizeDriver resolves canonical driver names and accepted aliases.
// An empty driver defaults to DefaultDriver (Turso).
func NormalizeDriver(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return DefaultDriver, nil
	case DriverSQLite, "local", "sqlite3", "local-sqlite", "file":
		return DriverSQLite, nil
	case DriverTurso, "turso-db", "tursodb", "libsql", "remote":
		return DriverTurso, nil
	case DriverFirestore, "google-firestore", "google_firestore", "gcp-firestore", "gcp_firestore", "firebase", "firehose", "google-firehose", "google_firehose":
		return DriverFirestore, nil
	default:
		return "", fmt.Errorf("%w %q: must be turso (tursodb, default), sqlite (local), or firestore (google-firestore/firehose)", ErrUnknownDriver, raw)
	}
}
