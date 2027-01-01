package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	libsql "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"

	"boat-tourism/internal/auth"
	"boat-tourism/internal/model"
	"boat-tourism/internal/secretbox"
)

const (
	DriverLocal = "local"
	DriverTurso = "turso"
)

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

type Options struct {
	Driver         string
	DBPath         string
	DatabaseURL    string
	AuthToken      string
	SeedConfigPath string
}

type Store struct {
	db     *sql.DB
	remote bool
}

func Open(dbPath, seedConfigPath string) (*Store, error) {
	return OpenWithOptions(Options{
		Driver:         DriverLocal,
		DBPath:         dbPath,
		SeedConfigPath: seedConfigPath,
	})
}

func OpenWithOptions(opts Options) (*Store, error) {
	driverName := strings.ToLower(strings.TrimSpace(opts.Driver))
	if driverName == "" {
		if strings.TrimSpace(opts.DatabaseURL) != "" {
			driverName = DriverTurso
		} else {
			driverName = DriverLocal
		}
	}

	var (
		db     *sql.DB
		remote bool
		err    error
	)

	switch driverName {
	case DriverLocal, "sqlite", "sqlite3", "file":
		if strings.TrimSpace(opts.DBPath) == "" {
			return nil, errors.New("local sqlite requires DBPath")
		}
		if err := os.MkdirAll(filepath.Dir(opts.DBPath), 0o755); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
		db, err = sql.Open("sqlite", opts.DBPath)
		if err != nil {
			return nil, fmt.Errorf("open sqlite: %w", err)
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)

		for _, pragma := range []string{
			"PRAGMA journal_mode = WAL;",
			"PRAGMA busy_timeout = 5000;",
			"PRAGMA foreign_keys = ON;",
		} {
			if _, err := db.Exec(pragma); err != nil {
				db.Close()
				return nil, fmt.Errorf("apply %s: %w", pragma, err)
			}
		}

	case DriverTurso, "libsql", "remote":
		dbURL := strings.TrimSpace(opts.DatabaseURL)
		if dbURL == "" {
			return nil, errors.New("remote sqlite requires DatabaseURL")
		}
		connectorOpts := make([]libsql.Option, 0, 1)
		if tok := strings.TrimSpace(opts.AuthToken); tok != "" {
			connectorOpts = append(connectorOpts, libsql.WithAuthToken(tok))
		}
		connector, err := libsql.NewConnector(dbURL, connectorOpts...)
		if err != nil {
			return nil, fmt.Errorf("configure remote sqlite (%s): %w", secretbox.RedactURL(dbURL), err)
		}
		db = sql.OpenDB(connector)
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(5)
		db.SetConnMaxIdleTime(20 * time.Second)

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			db.Close()
			return nil, fmt.Errorf("connect remote sqlite (%s): %w", secretbox.RedactURL(dbURL), err)
		}
		remote = true

	default:
		return nil, fmt.Errorf("unsupported sqlite driver %q", opts.Driver)
	}

	s := &Store{db: db, remote: remote}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.seedIfEmpty(opts.SeedConfigPath); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func slugID(text, prefix string) string {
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

func bookingReference() string {
	buf := make([]byte, 2)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("RR-%s-%s", time.Now().UTC().Format("20060102"), strings.ToUpper(hex.EncodeToString(buf)))
}

func (s *Store) migrate() error {
	schemaStatements := []string{
		`CREATE TABLE IF NOT EXISTS business_settings (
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
	logo_icon TEXT NOT NULL DEFAULT 'boat',
	logo_url TEXT NOT NULL DEFAULT '',
	service_noun TEXT NOT NULL DEFAULT '',
	labels_json TEXT NOT NULL DEFAULT '{}',
	theme_json TEXT NOT NULL DEFAULT '{}',
	features_json TEXT NOT NULL DEFAULT '{}',
	sections_json TEXT NOT NULL DEFAULT '[]',
	updated_at TEXT NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS photos (
	id TEXT PRIMARY KEY,
	src TEXT NOT NULL,
	alt TEXT NOT NULL,
	folder TEXT NOT NULL DEFAULT 'home',
	category TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS testimonials (
	id TEXT PRIMARY KEY,
	quote TEXT NOT NULL,
	author TEXT NOT NULL DEFAULT '',
	meta TEXT NOT NULL DEFAULT '',
	rating INTEGER NOT NULL DEFAULT 5,
	active INTEGER NOT NULL DEFAULT 1,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS packages (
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
	image_id TEXT NOT NULL,
	image_url TEXT NOT NULL DEFAULT '',
	active INTEGER NOT NULL DEFAULT 1,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	deleted_at TEXT NOT NULL DEFAULT '',
	deleted_by TEXT NOT NULL DEFAULT ''
)`,
		`CREATE TABLE IF NOT EXISTS bookings (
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
	created_at TEXT NOT NULL,
	deleted_at TEXT NOT NULL DEFAULT '',
	deleted_by TEXT NOT NULL DEFAULT ''
)`,
		`CREATE INDEX IF NOT EXISTS idx_bookings_created_at ON bookings(created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_bookings_travel_date ON bookings(travel_date)`,
		`CREATE INDEX IF NOT EXISTS idx_bookings_status ON bookings(status)`,
		`CREATE TABLE IF NOT EXISTS booking_activities (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	booking_id INTEGER NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
	author TEXT NOT NULL DEFAULT '',
	previous_status TEXT NOT NULL DEFAULT '',
	new_status TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
)`,
		`CREATE INDEX IF NOT EXISTS idx_booking_activities_booking_id ON booking_activities(booking_id, id DESC)`,
		`CREATE TABLE IF NOT EXISTS admin_users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS admin_sessions (
	token_hash TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL
)`,
		`CREATE INDEX IF NOT EXISTS idx_admin_sessions_expires ON admin_sessions(expires_at)`,
	}
	for _, stmt := range schemaStatements {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	if err := s.ensureBusinessSettingsColumns(); err != nil {
		return err
	}
	if err := s.ensurePhotoColumns(); err != nil {
		return err
	}
	if err := s.ensurePackageColumns(); err != nil {
		return err
	}
	if err := s.ensureBookingColumns(); err != nil {
		return err
	}
	return s.migrateLegacyPhotoTestimonials()
}

func (s *Store) ensurePhotoColumns() error {
	rows, err := s.db.Query("PRAGMA table_info(photos)")
	if err != nil {
		return err
	}
	defer rows.Close()
	existing := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !existing["category"] {
		if _, err := s.db.Exec("ALTER TABLE photos ADD COLUMN category TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("migrate photos.category: %w", err)
		}
	}
	return nil
}

func (s *Store) migrateLegacyPhotoTestimonials() error {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM testimonials").Scan(&count); err != nil || count > 0 {
		return err
	}
	rows, err := s.db.Query("PRAGMA table_info(photos)")
	if err != nil {
		return err
	}
	hasQuote := false
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "testimonial_quote" {
			hasQuote = true
		}
	}
	rows.Close()
	if !hasQuote {
		return nil
	}
	qRows, err := s.db.Query(`
		SELECT id, testimonial_quote, testimonial_author, testimonial_meta, testimonial_rating
		FROM photos
		WHERE TRIM(testimonial_quote) != ''
		ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return err
	}
	type legacyItem struct {
		photoID, quote, author, meta string
		rating                       int
	}
	var items []legacyItem
	for qRows.Next() {
		var it legacyItem
		if err := qRows.Scan(&it.photoID, &it.quote, &it.author, &it.meta, &it.rating); err != nil {
			qRows.Close()
			return err
		}
		items = append(items, it)
	}
	qRows.Close()
	if len(items) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ts := nowISO()
	for i, it := range items {
		rating := it.rating
		if rating < 0 || rating > 5 {
			rating = 5
		}
		id := fmt.Sprintf("migrated-%d-%s", i+1, it.photoID)
		if len(id) > 80 {
			id = id[:80]
		}
		if _, err := tx.Exec(`
			INSERT INTO testimonials (id, quote, author, meta, rating, active, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?, ?)`,
			id, strings.TrimSpace(it.quote), strings.TrimSpace(it.author), strings.TrimSpace(it.meta), rating, i, ts, ts,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE photos SET testimonial_quote = '', testimonial_author = '', testimonial_meta = ''`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ensureBusinessSettingsColumns() error {
	rows, err := s.db.Query("PRAGMA table_info(business_settings)")
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	additions := []struct{ name, ddl string }{
		{"labels_json", "ALTER TABLE business_settings ADD COLUMN labels_json TEXT NOT NULL DEFAULT '{}'"},
		{"logo_icon", "ALTER TABLE business_settings ADD COLUMN logo_icon TEXT NOT NULL DEFAULT 'boat'"},
		{"logo_url", "ALTER TABLE business_settings ADD COLUMN logo_url TEXT NOT NULL DEFAULT ''"},
		{"service_noun", "ALTER TABLE business_settings ADD COLUMN service_noun TEXT NOT NULL DEFAULT ''"},
		{"theme_json", "ALTER TABLE business_settings ADD COLUMN theme_json TEXT NOT NULL DEFAULT '{}'"},
		{"features_json", "ALTER TABLE business_settings ADD COLUMN features_json TEXT NOT NULL DEFAULT '{}'"},
		{"sections_json", "ALTER TABLE business_settings ADD COLUMN sections_json TEXT NOT NULL DEFAULT '[]'"},
	}
	for _, col := range additions {
		if !existing[col.name] {
			if _, err := s.db.Exec(col.ddl); err != nil {
				return fmt.Errorf("migrate business_settings.%s: %w", col.name, err)
			}
		}
	}
	return nil
}

func (s *Store) ensurePackageColumns() error {
	rows, err := s.db.Query("PRAGMA table_info(packages)")
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	additions := []struct{ name, ddl string }{
		{"package_type", "ALTER TABLE packages ADD COLUMN package_type TEXT NOT NULL DEFAULT 'sightseeing'"},
		{"persons", "ALTER TABLE packages ADD COLUMN persons INTEGER NOT NULL DEFAULT 1"},
		{"image_url", "ALTER TABLE packages ADD COLUMN image_url TEXT NOT NULL DEFAULT ''"},
		{"reporting_point", "ALTER TABLE packages ADD COLUMN reporting_point TEXT NOT NULL DEFAULT ''"},
		{"important_notes", "ALTER TABLE packages ADD COLUMN important_notes TEXT NOT NULL DEFAULT ''"},
		{"exclusions_json", "ALTER TABLE packages ADD COLUMN exclusions_json TEXT NOT NULL DEFAULT '[]'"},
		{"itinerary_json", "ALTER TABLE packages ADD COLUMN itinerary_json TEXT NOT NULL DEFAULT '[]'"},
		{"deleted_at", "ALTER TABLE packages ADD COLUMN deleted_at TEXT NOT NULL DEFAULT ''"},
		{"deleted_by", "ALTER TABLE packages ADD COLUMN deleted_by TEXT NOT NULL DEFAULT ''"},
	}
	for _, col := range additions {
		if !existing[col.name] {
			if _, err := s.db.Exec(col.ddl); err != nil {
				return fmt.Errorf("migrate packages.%s: %w", col.name, err)
			}
		}
	}
	if err := s.dropPackagesPhotoForeignKeyIfPresent(); err != nil {
		return err
	}
	if _, err := s.db.Exec("CREATE INDEX IF NOT EXISTS idx_packages_deleted_at ON packages(deleted_at)"); err != nil {
		return fmt.Errorf("create idx_packages_deleted_at: %w", err)
	}
	return nil
}

// dropPackagesPhotoForeignKeyIfPresent removes the legacy ON DELETE RESTRICT FK from packages.image_id
// so soft-deleted packages preserve their original image_id without blocking DeletePhoto.
// Live packages still block photo deletion via the application-level check in DeletePhoto.
func (s *Store) dropPackagesPhotoForeignKeyIfPresent() error {
	rows, err := s.db.Query("PRAGMA foreign_key_list(packages)")
	if err != nil {
		return err
	}
	hasPhotoFK := false
	for rows.Next() {
		var id, seq int
		var table, from, to, onUpdate, onDelete, match string
		if err := rows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			rows.Close()
			return err
		}
		if table == "photos" {
			hasPhotoFK = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasPhotoFK {
		return nil
	}

	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF;"); err != nil {
		return fmt.Errorf("disable foreign keys for packages migration: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(ctx, "PRAGMA foreign_keys = ON;")
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rebuildStatements := []string{
		`CREATE TABLE packages_soft_delete_migrated (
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
	image_id TEXT NOT NULL,
	image_url TEXT NOT NULL DEFAULT '',
	active INTEGER NOT NULL DEFAULT 1,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	deleted_at TEXT NOT NULL DEFAULT '',
	deleted_by TEXT NOT NULL DEFAULT ''
)`,
		`INSERT INTO packages_soft_delete_migrated
	(id, name, package_type, persons, duration, timing, summary, reporting_point, important_notes, pricing_json, highlights_json, exclusions_json, itinerary_json, image_id, image_url, active, sort_order, created_at, updated_at, deleted_at, deleted_by)
SELECT
	id, name, package_type, persons, duration, timing, summary, reporting_point, important_notes, pricing_json, highlights_json, exclusions_json, itinerary_json, image_id, image_url, active, sort_order, created_at, updated_at, deleted_at, deleted_by
FROM packages`,
		`DROP TABLE packages`,
		`ALTER TABLE packages_soft_delete_migrated RENAME TO packages`,
	}
	for _, stmt := range rebuildStatements {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate packages table for soft delete: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
		return fmt.Errorf("re-enable foreign keys after packages migration: %w", err)
	}
	return nil
}

func (s *Store) ensureBookingColumns() error {
	rows, err := s.db.Query("PRAGMA table_info(bookings)")
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	additions := []struct{ name, ddl string }{
		{"deleted_at", "ALTER TABLE bookings ADD COLUMN deleted_at TEXT NOT NULL DEFAULT ''"},
		{"deleted_by", "ALTER TABLE bookings ADD COLUMN deleted_by TEXT NOT NULL DEFAULT ''"},
	}
	for _, col := range additions {
		if !existing[col.name] {
			if _, err := s.db.Exec(col.ddl); err != nil {
				return fmt.Errorf("migrate bookings.%s: %w", col.name, err)
			}
		}
	}
	if _, err := s.db.Exec("CREATE INDEX IF NOT EXISTS idx_bookings_deleted_at ON bookings(deleted_at)"); err != nil {
		return fmt.Errorf("create idx_bookings_deleted_at: %w", err)
	}
	return nil
}

func (s *Store) seedIfEmpty(seedConfigPath string) error {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM business_settings").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	raw, err := os.ReadFile(seedConfigPath)
	if err != nil {
		return fmt.Errorf("read seed config: %w", err)
	}
	var seed model.SiteConfig
	seed.Labels = model.DefaultSiteLabels()
	seed.Theme = model.DefaultSiteTheme()
	seed.Features = model.DefaultSiteFeatures()
	seed.Sections = model.DefaultSiteSections()
	if err := json.Unmarshal(raw, &seed); err != nil {
		return fmt.Errorf("parse seed config: %w", err)
	}
	if strings.TrimSpace(seed.Business.LogoIcon) == "" {
		seed.Business.LogoIcon = "boat"
	}
	if len(seed.Features.PackageCategories) == 0 {
		seed.Features.PackageCategories = model.DefaultPackageCategories()
	}
	if len(seed.Sections) == 0 {
		seed.Sections = model.DefaultSiteSections()
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	ts := nowISO()
	demoVal := 0
	if seed.Demo {
		demoVal = 1
	}
	labelsBytes, _ := json.Marshal(seed.Labels)
	themeBytes, _ := json.Marshal(seed.Theme)
	featuresBytes, _ := json.Marshal(seed.Features)
	sectionsBytes, _ := json.Marshal(seed.Sections)
	if _, err := tx.Exec(`
		INSERT INTO business_settings
			(id, demo, name, village, region, tagline, description, phone, secondary_phone, email, address, hours, map_url, logo_icon, logo_url, service_noun, labels_json, theme_json, features_json, sections_json, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		demoVal, seed.Business.Name, seed.Business.Village, seed.Business.Region,
		seed.Business.Tagline, seed.Business.Description, seed.Business.Phone,
		seed.Business.SecondaryPhone, seed.Business.Email, seed.Business.Address,
		seed.Business.Hours, seed.Business.MapURL, seed.Business.LogoIcon,
		seed.Business.LogoURL, seed.Business.ServiceNoun,
		string(labelsBytes), string(themeBytes), string(featuresBytes), string(sectionsBytes), ts,
	); err != nil {
		return err
	}

	for i, photo := range seed.Photos {
		enabled := 0
		if photo.Enabled {
			enabled = 1
		}
		folder := photo.Folder
		if folder == "" {
			folder = "home"
		}
		if _, err := tx.Exec(`
			INSERT INTO photos (id, src, alt, folder, category, enabled, sort_order, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			photo.ID, photo.Src, photo.Alt, folder, strings.TrimSpace(photo.Category), enabled, i, ts,
		); err != nil {
			return err
		}
	}

	for i, item := range seed.Testimonials {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = fmt.Sprintf("review-%d", i+1)
		}
		rating := item.Rating
		if rating < 0 || rating > 5 {
			rating = 5
		}
		activeVal := 0
		if item.Active {
			activeVal = 1
		}
		if _, err := tx.Exec(`
			INSERT INTO testimonials (id, quote, author, meta, rating, active, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, strings.TrimSpace(item.Quote), strings.TrimSpace(item.Author),
			strings.TrimSpace(item.Meta), rating, activeVal, i, ts, ts,
		); err != nil {
			return err
		}
	}

	for i, pkg := range seed.Packages {
		pricingJSON, _ := json.Marshal(pkg.Pricing)
		highlightsJSON, _ := json.Marshal(pkg.Highlights)
		exclusions := pkg.Exclusions
		if exclusions == nil {
			exclusions = []string{}
		}
		exclusionsJSON, _ := json.Marshal(exclusions)
		itinerary := pkg.Itinerary
		if itinerary == nil {
			itinerary = []model.ItineraryDay{}
		}
		itineraryJSON, _ := json.Marshal(itinerary)
		pkgType := pkg.PackageType
		if pkgType == "" {
			pkgType = "sightseeing"
		}
		persons := pkg.Persons
		if persons < 1 {
			persons = 1
		}
		if _, err := tx.Exec(`
			INSERT INTO packages
				(id, name, package_type, persons, duration, timing, summary, reporting_point, important_notes, pricing_json, highlights_json, exclusions_json, itinerary_json, image_id, image_url, active, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
			pkg.ID, pkg.Name, pkgType, persons, pkg.Duration, pkg.Timing, pkg.Summary,
			pkg.ReportingPoint, pkg.ImportantNotes,
			string(pricingJSON), string(highlightsJSON), string(exclusionsJSON), string(itineraryJSON),
			pkg.ImageID, pkg.ImageURL, i, ts, ts,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) EnsureAdminUser(username, password string, isProduction bool) (finalUser string, generatedPassword string, err error) {
	username = strings.TrimSpace(username)
	ts := nowISO()

	if username != "" && password != "" {
		hash, err := auth.HashPassword(password)
		if err != nil {
			return "", "", err
		}
		var existingID int64
		scanErr := s.db.QueryRow("SELECT id FROM admin_users WHERE username = ?", username).Scan(&existingID)
		if scanErr == nil {
			_, err = s.db.Exec("UPDATE admin_users SET password_hash = ?, updated_at = ? WHERE id = ?", hash, ts, existingID)
			return username, "", err
		}
		if !errors.Is(scanErr, sql.ErrNoRows) {
			return "", "", scanErr
		}
		_, err = s.db.Exec("INSERT INTO admin_users (username, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?)", username, hash, ts, ts)
		return username, "", err
	}

	var existingUser string
	if err := s.db.QueryRow("SELECT username FROM admin_users ORDER BY id ASC LIMIT 1").Scan(&existingUser); err == nil {
		return existingUser, "", nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}

	if isProduction {
		return "", "", errors.New("ADMIN_USERNAME and ADMIN_PASSWORD environment variables are required in production")
	}

	if username == "" {
		username = "admin"
	}
	raw := make([]byte, 9)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	generatedPassword = base64.RawURLEncoding.EncodeToString(raw)
	hash, err := auth.HashPassword(generatedPassword)
	if err != nil {
		return "", "", err
	}
	if _, err := s.db.Exec("INSERT INTO admin_users (username, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?)", username, hash, ts, ts); err != nil {
		return "", "", err
	}
	return username, generatedPassword, nil
}

func (s *Store) AuthenticateAdmin(username, password string) (*model.AdminUser, error) {
	var u model.AdminUser
	var hash string
	err := s.db.QueryRow("SELECT id, username, password_hash FROM admin_users WHERE username = ?", strings.TrimSpace(username)).Scan(&u.ID, &u.Username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !auth.VerifyPassword(password, hash) {
		return nil, nil
	}
	return &u, nil
}

func (s *Store) ChangeAdminPassword(userID int64, currentPassword, newPassword string) error {
	var hash string
	if err := s.db.QueryRow("SELECT password_hash FROM admin_users WHERE id = ?", userID).Scan(&hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrNotFound
		}
		return err
	}
	if !auth.VerifyPassword(currentPassword, hash) {
		return errors.New("Current password is incorrect.")
	}
	nextHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("UPDATE admin_users SET password_hash = ?, updated_at = ? WHERE id = ?", nextHash, nowISO(), userID)
	return err
}

func (s *Store) CreateSession(userID int64) (string, error) {
	rawToken, err := auth.GenerateToken(32)
	if err != nil {
		return "", err
	}
	ts := nowISO()
	expiresAt := time.Now().UTC().Add(auth.SessionTTL).Format(time.RFC3339)
	_, _ = s.db.Exec("DELETE FROM admin_sessions WHERE expires_at <= ?", ts)
	_, err = s.db.Exec(
		"INSERT INTO admin_sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)",
		auth.HashSessionToken(rawToken), userID, ts, expiresAt,
	)
	if err != nil {
		return "", err
	}
	return rawToken, nil
}

func (s *Store) GetSessionUser(rawToken string) (*model.AdminUser, error) {
	if rawToken == "" {
		return nil, nil
	}
	var u model.AdminUser
	var expiresAt string
	tokenHash := auth.HashSessionToken(rawToken)
	err := s.db.QueryRow(`
		SELECT u.id, u.username, s.expires_at
		FROM admin_sessions s
		JOIN admin_users u ON u.id = s.user_id
		WHERE s.token_hash = ?`, tokenHash,
	).Scan(&u.ID, &u.Username, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if expiresAt <= nowISO() {
		_, _ = s.db.Exec("DELETE FROM admin_sessions WHERE token_hash = ?", tokenHash)
		return nil, nil
	}
	return &u, nil
}

func (s *Store) DeleteSession(rawToken string) error {
	if rawToken == "" {
		return nil
	}
	_, err := s.db.Exec("DELETE FROM admin_sessions WHERE token_hash = ?", auth.HashSessionToken(rawToken))
	return err
}

func (s *Store) DeleteOtherSessions(userID int64, keepRawToken string) error {
	if keepRawToken == "" {
		_, err := s.db.Exec("DELETE FROM admin_sessions WHERE user_id = ?", userID)
		return err
	}
	_, err := s.db.Exec("DELETE FROM admin_sessions WHERE user_id = ? AND token_hash != ?", userID, auth.HashSessionToken(keepRawToken))
	return err
}

func (s *Store) GetSettings() (*model.SiteSettings, error) {
	var demo int
	var b model.Business
	var labelsRaw, themeRaw, featuresRaw, sectionsRaw string
	err := s.db.QueryRow(`
		SELECT demo, name, village, region, tagline, description, phone, secondary_phone, email, address, hours, map_url,
		       logo_icon, logo_url, service_noun, labels_json, theme_json, features_json, sections_json
		FROM business_settings WHERE id = 1`,
	).Scan(
		&demo, &b.Name, &b.Village, &b.Region, &b.Tagline, &b.Description,
		&b.Phone, &b.SecondaryPhone, &b.Email, &b.Address, &b.Hours, &b.MapURL,
		&b.LogoIcon, &b.LogoURL, &b.ServiceNoun,
		&labelsRaw, &themeRaw, &featuresRaw, &sectionsRaw,
	)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(b.LogoIcon) == "" {
		b.LogoIcon = "boat"
	}
	labels := model.DefaultSiteLabels()
	if strings.TrimSpace(labelsRaw) != "" {
		_ = json.Unmarshal([]byte(labelsRaw), &labels)
	}
	theme := model.DefaultSiteTheme()
	if strings.TrimSpace(themeRaw) != "" && strings.TrimSpace(themeRaw) != "{}" {
		_ = json.Unmarshal([]byte(themeRaw), &theme)
	}
	features := model.DefaultSiteFeatures()
	if strings.TrimSpace(featuresRaw) != "" && strings.TrimSpace(featuresRaw) != "{}" {
		_ = json.Unmarshal([]byte(featuresRaw), &features)
	}
	if len(features.PackageCategories) == 0 {
		features.PackageCategories = model.DefaultPackageCategories()
	}
	if features.BookingMaxGuests < 1 {
		features.BookingMaxGuests = 50
	}
	sections := model.DefaultSiteSections()
	if strings.TrimSpace(sectionsRaw) != "" && strings.TrimSpace(sectionsRaw) != "[]" {
		var parsed []model.SiteSection
		if json.Unmarshal([]byte(sectionsRaw), &parsed) == nil && len(parsed) > 0 {
			for i := range parsed {
				if strings.TrimSpace(parsed[i].Panel) == "" {
					parsed[i].Panel = model.DefaultPanelForType(parsed[i].Type)
				}
			}
			sections = parsed
		}
	}
	return &model.SiteSettings{
		Demo:     demo != 0,
		Business: b,
		Labels:   labels,
		Theme:    theme,
		Features: features,
		Sections: sections,
	}, nil
}

func (s *Store) UpdateSettings(payload model.SettingsPayload) (*model.SiteSettings, error) {
	current, err := s.GetSettings()
	if err != nil {
		return nil, err
	}
	next := payload.Business
	if strings.TrimSpace(next.LogoIcon) == "" {
		next.LogoIcon = current.Business.LogoIcon
	}
	if err := model.ValidateBusiness(&next); err != nil {
		return nil, err
	}
	nextLabels := current.Labels
	if payload.Labels != nil {
		nextLabels = *payload.Labels
		if err := model.ValidateSiteLabels(&nextLabels); err != nil {
			return nil, err
		}
	}
	nextTheme := current.Theme
	if payload.Theme != nil {
		nextTheme = *payload.Theme
		if err := model.ValidateSiteTheme(&nextTheme); err != nil {
			return nil, err
		}
	}
	nextFeatures := current.Features
	if payload.Features != nil {
		nextFeatures = *payload.Features
		if err := model.ValidateSiteFeatures(&nextFeatures); err != nil {
			return nil, err
		}
	}
	nextSections := current.Sections
	if payload.Sections != nil {
		nextSections = *payload.Sections
		if err := model.ValidateSiteSections(&nextSections); err != nil {
			return nil, err
		}
	}
	demo := current.Demo
	if payload.Demo != nil {
		demo = *payload.Demo
	}
	demoVal := 0
	if demo {
		demoVal = 1
	}
	labelsBytes, _ := json.Marshal(nextLabels)
	themeBytes, _ := json.Marshal(nextTheme)
	featuresBytes, _ := json.Marshal(nextFeatures)
	sectionsBytes, _ := json.Marshal(nextSections)
	_, err = s.db.Exec(`
		UPDATE business_settings
		SET demo = ?, name = ?, village = ?, region = ?, tagline = ?, description = ?,
		    phone = ?, secondary_phone = ?, email = ?, address = ?, hours = ?, map_url = ?,
		    logo_icon = ?, logo_url = ?, service_noun = ?,
		    labels_json = ?, theme_json = ?, features_json = ?, sections_json = ?, updated_at = ?
		WHERE id = 1`,
		demoVal, next.Name, next.Village, next.Region, next.Tagline, next.Description,
		next.Phone, next.SecondaryPhone, next.Email, next.Address, next.Hours, next.MapURL,
		next.LogoIcon, next.LogoURL, next.ServiceNoun,
		string(labelsBytes), string(themeBytes), string(featuresBytes), string(sectionsBytes), nowISO(),
	)
	if err != nil {
		return nil, err
	}
	return s.GetSettings()
}

func (s *Store) ListPhotos() ([]model.Photo, error) {
	rows, err := s.db.Query(`
		SELECT id, src, alt, folder, category, enabled, sort_order
		FROM photos
		ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	photos := make([]model.Photo, 0)
	for rows.Next() {
		var p model.Photo
		var enabled int
		if err := rows.Scan(&p.ID, &p.Src, &p.Alt, &p.Folder, &p.Category, &enabled, &p.SortOrder); err != nil {
			return nil, err
		}
		p.Enabled = enabled != 0
		photos = append(photos, p)
	}
	return photos, rows.Err()
}

func (s *Store) AddPhoto(src, alt, folder, category string, enabled bool) (*model.Photo, error) {
	existing, err := s.ListPhotos()
	if err != nil {
		return nil, err
	}
	if len(existing) >= model.MaxPhotos {
		return nil, fmt.Errorf("You can keep up to %d photos. Remove an older photo first.", model.MaxPhotos)
	}
	if folder == "" {
		folder = "home"
	}
	p := model.Photo{
		ID:       slugID(alt, "photo"),
		Src:      src,
		Alt:      alt,
		Folder:   folder,
		Category: category,
		Enabled:  enabled,
	}
	if err := model.ValidatePhoto(&p); err != nil {
		return nil, err
	}
	nextOrder := 0
	for _, item := range existing {
		if item.SortOrder >= nextOrder {
			nextOrder = item.SortOrder + 1
		}
	}
	enabledVal := 0
	if p.Enabled {
		enabledVal = 1
	}
	_, err = s.db.Exec(
		`INSERT INTO photos (id, src, alt, folder, category, enabled, sort_order, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Src, p.Alt, p.Folder, p.Category, enabledVal, nextOrder, nowISO(),
	)
	if err != nil {
		return nil, err
	}
	p.SortOrder = nextOrder
	return &p, nil
}

func (s *Store) UpdatePhoto(id string, alt, folder, category *string, enabled *bool) (*model.Photo, error) {
	var p model.Photo
	var en int
	err := s.db.QueryRow(`SELECT id, src, alt, folder, category, enabled, sort_order FROM photos WHERE id = ?`, id).
		Scan(&p.ID, &p.Src, &p.Alt, &p.Folder, &p.Category, &en, &p.SortOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Enabled = en != 0
	if alt != nil {
		p.Alt = *alt
	}
	if folder != nil {
		p.Folder = *folder
	}
	if category != nil {
		p.Category = *category
	}
	if enabled != nil {
		p.Enabled = *enabled
	}
	if err := model.ValidatePhoto(&p); err != nil {
		return nil, err
	}
	if !p.Enabled {
		var otherEnabled int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM photos WHERE enabled = 1 AND id != ?", id).Scan(&otherEnabled); err != nil {
			return nil, err
		}
		if otherEnabled < 1 {
			return nil, errors.New("Keep at least one photo enabled for the homepage.")
		}
	}
	enabledVal := 0
	if p.Enabled {
		enabledVal = 1
	}
	_, err = s.db.Exec(`UPDATE photos SET alt = ?, folder = ?, category = ?, enabled = ? WHERE id = ?`, p.Alt, p.Folder, p.Category, enabledVal, id)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) ReorderPhotos(ids []string) ([]model.Photo, error) {
	existing, err := s.ListPhotos()
	if err != nil {
		return nil, err
	}
	if len(ids) != len(existing) {
		return nil, errors.New("Invalid photo order.")
	}
	valid := make(map[string]bool, len(existing))
	for _, p := range existing {
		valid[p.ID] = true
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !valid[id] || seen[id] {
			return nil, errors.New("Invalid photo order.")
		}
		seen[id] = true
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for i, id := range ids {
		if _, err := tx.Exec("UPDATE photos SET sort_order = ? WHERE id = ?", i, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListPhotos()
}

func (s *Store) DeletePhoto(id string) (*model.Photo, error) {
	var p model.Photo
	var en int
	err := s.db.QueryRow("SELECT id, src, alt, folder, category, enabled, sort_order FROM photos WHERE id = ?", id).
		Scan(&p.ID, &p.Src, &p.Alt, &p.Folder, &p.Category, &en, &p.SortOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Enabled = en != 0

	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM photos").Scan(&total); err != nil {
		return nil, err
	}
	if total <= 1 {
		return nil, errors.New("Keep at least one photo on the website.")
	}
	var usedBy string
	err = s.db.QueryRow("SELECT name FROM packages WHERE image_id = ? AND deleted_at = '' LIMIT 1", id).Scan(&usedBy)
	if err == nil {
		return nil, fmt.Errorf("Photo is used by package %q. Choose another photo for that package first.", usedBy)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if p.Enabled {
		var otherEnabled int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM photos WHERE enabled = 1 AND id != ?", id).Scan(&otherEnabled); err != nil {
			return nil, err
		}
		if otherEnabled < 1 {
			return nil, errors.New("Enable another homepage photo before removing this one.")
		}
	}
	if _, err := s.db.Exec("DELETE FROM photos WHERE id = ?", id); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) ListPackages(activeOnly bool) ([]model.Package, error) {
	q := "SELECT id, name, package_type, persons, duration, timing, summary, reporting_point, important_notes, pricing_json, highlights_json, exclusions_json, itinerary_json, image_id, image_url, active, sort_order FROM packages WHERE deleted_at = ''"
	if activeOnly {
		q += " AND active = 1"
	}
	q += " ORDER BY sort_order ASC, created_at ASC"
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.Package, 0)
	for rows.Next() {
		var pkg model.Package
		var pricingRaw, highlightsRaw, exclusionsRaw, itineraryRaw string
		var active int
		if err := rows.Scan(&pkg.ID, &pkg.Name, &pkg.PackageType, &pkg.Persons, &pkg.Duration, &pkg.Timing, &pkg.Summary, &pkg.ReportingPoint, &pkg.ImportantNotes, &pricingRaw, &highlightsRaw, &exclusionsRaw, &itineraryRaw, &pkg.ImageID, &pkg.ImageURL, &active, &pkg.SortOrder); err != nil {
			return nil, err
		}
		if pkg.PackageType == "" {
			pkg.PackageType = "sightseeing"
		}
		if pkg.Persons < 1 {
			pkg.Persons = 1
		}
		pkg.Active = active != 0
		_ = json.Unmarshal([]byte(pricingRaw), &pkg.Pricing)
		_ = json.Unmarshal([]byte(highlightsRaw), &pkg.Highlights)
		_ = json.Unmarshal([]byte(exclusionsRaw), &pkg.Exclusions)
		_ = json.Unmarshal([]byte(itineraryRaw), &pkg.Itinerary)
		if pkg.Pricing == nil {
			pkg.Pricing = []model.PriceTier{}
		}
		if pkg.Highlights == nil {
			pkg.Highlights = []string{}
		}
		if pkg.Exclusions == nil {
			pkg.Exclusions = []string{}
		}
		if pkg.Itinerary == nil {
			pkg.Itinerary = []model.ItineraryDay{}
		}
		for i := range pkg.Itinerary {
			if pkg.Itinerary[i].Stops == nil {
				pkg.Itinerary[i].Stops = []model.ItineraryStop{}
			}
		}
		list = append(list, pkg)
	}
	return list, rows.Err()
}

func (s *Store) UpsertPackage(id string, input model.Package) (*model.Package, error) {
	photos, err := s.ListPhotos()
	if err != nil {
		return nil, err
	}
	photoIDs := make(map[string]bool, len(photos))
	for _, p := range photos {
		photoIDs[p.ID] = true
	}
	if strings.TrimSpace(input.ImageID) == "" && strings.TrimSpace(input.ImageURL) != "" && len(photos) > 0 {
		input.ImageID = photos[0].ID
	}

	var exists bool
	var existingActive int
	if id != "" {
		err := s.db.QueryRow("SELECT active FROM packages WHERE id = ? AND deleted_at = ''", id).Scan(&existingActive)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		exists = true
		input.ID = id
	} else {
		all, err := s.ListPackages(false)
		if err != nil {
			return nil, err
		}
		if len(all) >= model.MaxPackages {
			return nil, fmt.Errorf("You can keep up to %d packages.", model.MaxPackages)
		}
		input.ID = slugID(input.Name, "pkg")
	}

	features := model.DefaultSiteFeatures()
	if settings, sErr := s.GetSettings(); sErr == nil && settings != nil {
		features = settings.Features
	}
	if err := model.ValidatePackageWithFeatures(&input, photoIDs, features); err != nil {
		return nil, err
	}

	if exists && existingActive != 0 && !input.Active {
		var otherActive int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM packages WHERE active = 1 AND deleted_at = '' AND id != ?", input.ID).Scan(&otherActive); err != nil {
			return nil, err
		}
		if otherActive < 1 {
			return nil, errors.New("Keep at least one active package visible on the website.")
		}
	}

	pricingJSON, _ := json.Marshal(input.Pricing)
	highlightsJSON, _ := json.Marshal(input.Highlights)
	exclusionsJSON, _ := json.Marshal(input.Exclusions)
	itineraryJSON, _ := json.Marshal(input.Itinerary)
	activeVal := 0
	if input.Active {
		activeVal = 1
	}
	ts := nowISO()

	if exists {
		_, err = s.db.Exec(`
			UPDATE packages
			SET name = ?, package_type = ?, persons = ?, duration = ?, timing = ?, summary = ?, reporting_point = ?, important_notes = ?, pricing_json = ?, highlights_json = ?, exclusions_json = ?, itinerary_json = ?, image_id = ?, image_url = ?, active = ?, updated_at = ?
			WHERE id = ? AND deleted_at = ''`,
			input.Name, input.PackageType, input.Persons, input.Duration, input.Timing, input.Summary, input.ReportingPoint, input.ImportantNotes, string(pricingJSON), string(highlightsJSON), string(exclusionsJSON), string(itineraryJSON), input.ImageID, input.ImageURL, activeVal, ts, input.ID,
		)
	} else {
		var maxOrder sql.NullInt64
		_ = s.db.QueryRow("SELECT MAX(sort_order) FROM packages WHERE deleted_at = ''").Scan(&maxOrder)
		nextOrder := 0
		if maxOrder.Valid {
			nextOrder = int(maxOrder.Int64) + 1
		}
		input.SortOrder = nextOrder
		_, err = s.db.Exec(`
			INSERT INTO packages
				(id, name, package_type, persons, duration, timing, summary, reporting_point, important_notes, pricing_json, highlights_json, exclusions_json, itinerary_json, image_id, image_url, active, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			input.ID, input.Name, input.PackageType, input.Persons, input.Duration, input.Timing, input.Summary, input.ReportingPoint, input.ImportantNotes, string(pricingJSON), string(highlightsJSON), string(exclusionsJSON), string(itineraryJSON), input.ImageID, input.ImageURL, activeVal, nextOrder, ts, ts,
		)
	}
	if err != nil {
		return nil, err
	}
	all, err := s.ListPackages(false)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == input.ID {
			return &all[i], nil
		}
	}
	return &input, nil
}

func (s *Store) ReorderPackages(ids []string) ([]model.Package, error) {
	existing, err := s.ListPackages(false)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(existing) {
		return nil, errors.New("Invalid package order.")
	}
	valid := make(map[string]bool, len(existing))
	for _, p := range existing {
		valid[p.ID] = true
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !valid[id] || seen[id] {
			return nil, errors.New("Invalid package order.")
		}
		seen[id] = true
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for i, id := range ids {
		if _, err := tx.Exec("UPDATE packages SET sort_order = ? WHERE id = ? AND deleted_at = ''", i, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListPackages(false)
}

func (s *Store) DeletePackage(id, deletedBy string) error {
	cleanBy := strings.TrimSpace(deletedBy)
	if cleanBy == "" {
		cleanBy = "admin"
	}
	var active int
	err := s.db.QueryRow("SELECT active FROM packages WHERE id = ? AND deleted_at = ''", id).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrNotFound
	}
	if err != nil {
		return err
	}
	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM packages WHERE deleted_at = ''").Scan(&total); err != nil {
		return err
	}
	if total <= 1 {
		return errors.New("Keep at least one package on the website.")
	}
	if active != 0 {
		var otherActive int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM packages WHERE active = 1 AND deleted_at = '' AND id != ?", id).Scan(&otherActive); err != nil {
			return err
		}
		if otherActive < 1 {
			return errors.New("Activate another package before deleting this one.")
		}
	}
	ts := nowISO()
	res, err := s.db.Exec(
		"UPDATE packages SET active = 0, deleted_at = ?, deleted_by = ?, updated_at = ? WHERE id = ? AND deleted_at = ''",
		ts, cleanBy, ts, id,
	)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (s *Store) ListTestimonials(activeOnly bool) ([]model.Testimonial, error) {
	query := `
		SELECT id, quote, author, meta, rating, active, sort_order
		FROM testimonials`
	if activeOnly {
		query += " WHERE active = 1"
	}
	query += " ORDER BY sort_order ASC, created_at ASC"
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Testimonial, 0)
	for rows.Next() {
		var t model.Testimonial
		var active int
		if err := rows.Scan(&t.ID, &t.Quote, &t.Author, &t.Meta, &t.Rating, &active, &t.SortOrder); err != nil {
			return nil, err
		}
		t.Active = active != 0
		items = append(items, t)
	}
	return items, rows.Err()
}

func (s *Store) UpsertTestimonial(id string, input model.Testimonial) (*model.Testimonial, error) {
	var exists bool
	if id != "" {
		input.ID = id
		var count int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM testimonials WHERE id = ?", id).Scan(&count); err != nil {
			return nil, err
		}
		if count == 0 {
			return nil, model.ErrNotFound
		}
		exists = true
	} else {
		var total int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM testimonials").Scan(&total); err != nil {
			return nil, err
		}
		if total >= model.MaxTestimonials {
			return nil, fmt.Errorf("You can keep up to %d testimonials. Remove an older one first.", model.MaxTestimonials)
		}
		if strings.TrimSpace(input.ID) == "" {
			base := input.Author
			if strings.TrimSpace(base) == "" {
				base = "review"
			}
			input.ID = slugID(base, "review")
		}
	}

	if err := model.ValidateTestimonial(&input); err != nil {
		return nil, err
	}

	activeVal := 0
	if input.Active {
		activeVal = 1
	}
	ts := nowISO()

	if exists {
		_, err := s.db.Exec(`
			UPDATE testimonials
			SET quote = ?, author = ?, meta = ?, rating = ?, active = ?, updated_at = ?
			WHERE id = ?`,
			input.Quote, input.Author, input.Meta, input.Rating, activeVal, ts, input.ID,
		)
		if err != nil {
			return nil, err
		}
	} else {
		var maxOrder sql.NullInt64
		_ = s.db.QueryRow("SELECT MAX(sort_order) FROM testimonials").Scan(&maxOrder)
		nextOrder := 0
		if maxOrder.Valid {
			nextOrder = int(maxOrder.Int64) + 1
		}
		input.SortOrder = nextOrder
		_, err := s.db.Exec(`
			INSERT INTO testimonials
				(id, quote, author, meta, rating, active, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			input.ID, input.Quote, input.Author, input.Meta, input.Rating, activeVal, nextOrder, ts, ts,
		)
		if err != nil {
			return nil, err
		}
	}

	all, err := s.ListTestimonials(false)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == input.ID {
			return &all[i], nil
		}
	}
	return &input, nil
}

func (s *Store) ReorderTestimonials(ids []string) ([]model.Testimonial, error) {
	existing, err := s.ListTestimonials(false)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(existing) {
		return nil, errors.New("Invalid testimonial order.")
	}
	valid := make(map[string]bool, len(existing))
	for _, t := range existing {
		valid[t.ID] = true
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !valid[id] || seen[id] {
			return nil, errors.New("Invalid testimonial order.")
		}
		seen[id] = true
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for i, id := range ids {
		if _, err := tx.Exec("UPDATE testimonials SET sort_order = ? WHERE id = ?", i, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListTestimonials(false)
}

func (s *Store) DeleteTestimonial(id string) error {
	res, err := s.db.Exec("DELETE FROM testimonials WHERE id = ?", id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (s *Store) GetPublicSiteConfig() (*model.SiteConfig, error) {
	settings, err := s.GetSettings()
	if err != nil {
		return nil, err
	}
	photos, err := s.ListPhotos()
	if err != nil {
		return nil, err
	}
	packages, err := s.ListPackages(true)
	if err != nil {
		return nil, err
	}
	if len(packages) == 0 {
		all, err := s.ListPackages(false)
		if err != nil {
			return nil, err
		}
		if len(all) > 0 {
			packages = all[:1]
		}
	}
	testimonials, err := s.ListTestimonials(true)
	if err != nil {
		return nil, err
	}
	return &model.SiteConfig{
		Version:      1,
		Demo:         settings.Demo,
		Business:     settings.Business,
		Labels:       settings.Labels,
		Theme:        settings.Theme,
		Features:     settings.Features,
		Sections:     settings.Sections,
		Photos:       photos,
		Packages:     packages,
		Testimonials: testimonials,
	}, nil
}

func (s *Store) CreateBooking(in model.BookingInput) (*model.Booking, error) {
	maxGuests := 50
	if settings, sErr := s.GetSettings(); sErr == nil && settings != nil && settings.Features.BookingMaxGuests > 0 {
		maxGuests = settings.Features.BookingMaxGuests
	}
	if err := model.ValidateBookingInputWithMax(&in, maxGuests); err != nil {
		return nil, err
	}
	var pkgID sql.NullString
	pkgName := "Help me choose"
	if in.PackageID != "help" {
		err := s.db.QueryRow("SELECT name FROM packages WHERE id = ? AND active = 1 AND deleted_at = ''", in.PackageID).Scan(&pkgName)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("The selected package is no longer available. Please choose another package.")
		}
		if err != nil {
			return nil, err
		}
		pkgID = sql.NullString{String: in.PackageID, Valid: true}
	}

	ref := bookingReference()
	ts := nowISO()
	res, err := s.db.Exec(`
		INSERT INTO bookings
			(reference, customer_name, customer_phone, customer_email, package_id, package_name, travel_date, guests, notes, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?)`,
		ref, in.CustomerName, in.CustomerPhone, in.CustomerEmail, pkgID, pkgName, in.TravelDate, in.Guests, in.Notes, ts,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetBookingByID(id)
}

func escapeLikePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.ToLower(s)) + "%"
}

func buildBookingWhere(q model.BookingQuery) (string, []any) {
	clauses := []string{"deleted_at = ''"}
	args := make([]any, 0, 10)
	now := time.Now().UTC()

	switch q.Range {
	case "today":
		if q.From != "" {
			clauses = append(clauses, "created_at >= ?")
			args = append(args, q.From)
		} else {
			startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
			clauses = append(clauses, "created_at >= ?")
			args = append(args, startOfDay)
		}
		if q.To != "" {
			clauses = append(clauses, "created_at <= ?")
			args = append(args, q.To)
		}
	case "7d":
		cutoff := now.Add(-7 * 24 * time.Hour).Format(time.RFC3339)
		clauses = append(clauses, "created_at >= ?")
		args = append(args, cutoff)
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
		clauses = append(clauses, "created_at >= ?")
		args = append(args, cutoff)
	case "custom":
		if q.From != "" {
			clauses = append(clauses, "created_at >= ?")
			args = append(args, q.From)
		}
		if q.To != "" {
			clauses = append(clauses, "created_at <= ?")
			args = append(args, q.To)
		}
	case "all":
		// no booking-time filter
	default:
		cutoff := now.Add(-30 * 24 * time.Hour).Format(time.RFC3339)
		clauses = append(clauses, "created_at >= ?")
		args = append(args, cutoff)
	}

	todayDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch q.TripRange {
	case "today":
		d := q.TripFrom
		if d == "" {
			d = todayDate.Format("2006-01-02")
		}
		clauses = append(clauses, "travel_date = ?")
		args = append(args, d)
	case "tomorrow":
		d := q.TripFrom
		if d == "" {
			d = todayDate.AddDate(0, 0, 1).Format("2006-01-02")
		}
		clauses = append(clauses, "travel_date = ?")
		args = append(args, d)
	case "week":
		fromDate := q.TripFrom
		toDate := q.TripTo
		if fromDate == "" {
			fromDate = todayDate.Format("2006-01-02")
		}
		if toDate == "" {
			toDate = todayDate.AddDate(0, 0, 6).Format("2006-01-02")
		}
		clauses = append(clauses, "travel_date >= ? AND travel_date <= ?")
		args = append(args, fromDate, toDate)
	case "30d":
		fromDate := q.TripFrom
		toDate := q.TripTo
		if fromDate == "" {
			fromDate = todayDate.Format("2006-01-02")
		}
		if toDate == "" {
			toDate = todayDate.AddDate(0, 0, 29).Format("2006-01-02")
		}
		clauses = append(clauses, "travel_date >= ? AND travel_date <= ?")
		args = append(args, fromDate, toDate)
	case "custom":
		if q.TripFrom != "" {
			clauses = append(clauses, "travel_date >= ?")
			args = append(args, q.TripFrom)
		}
		if q.TripTo != "" {
			clauses = append(clauses, "travel_date <= ?")
			args = append(args, q.TripTo)
		}
	}

	if q.Status != "" && q.Status != "all" && model.ValidBookingStatuses[q.Status] {
		clauses = append(clauses, "status = ?")
		args = append(args, q.Status)
	}
	if q.Search != "" {
		pat := escapeLikePattern(q.Search)
		if q.SearchMasked {
			clauses = append(clauses, `(
				LOWER(reference) LIKE ? ESCAPE '\' OR
				LOWER(package_name) LIKE ? ESCAPE '\' OR
				LOWER(travel_date) LIKE ? ESCAPE '\' OR
				LOWER(status) LIKE ? ESCAPE '\'
			)`)
			args = append(args, pat, pat, pat, pat)
		} else {
			clauses = append(clauses, `(
				LOWER(reference) LIKE ? ESCAPE '\' OR
				LOWER(customer_name) LIKE ? ESCAPE '\' OR
				LOWER(customer_phone) LIKE ? ESCAPE '\' OR
				LOWER(customer_email) LIKE ? ESCAPE '\' OR
				LOWER(package_name) LIKE ? ESCAPE '\' OR
				LOWER(travel_date) LIKE ? ESCAPE '\' OR
				LOWER(status) LIKE ? ESCAPE '\'
			)`)
			args = append(args, pat, pat, pat, pat, pat, pat, pat)
		}
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

const bookingListColumns = `id, reference, customer_name, customer_phone, customer_email, COALESCE(package_id, ''), package_name, travel_date, guests, notes, status, created_at,
	(SELECT COUNT(*) FROM booking_activities ba WHERE ba.booking_id = bookings.id AND ba.note != '') AS admin_note_count,
	COALESCE((SELECT ba.note FROM booking_activities ba WHERE ba.booking_id = bookings.id AND ba.note != '' ORDER BY ba.id DESC LIMIT 1), '') AS latest_admin_note`

func (s *Store) ListBookings(rangeFilter, statusFilter string) ([]model.Booking, error) {
	where, args := buildBookingWhere(model.NormalizeBookingQuery(model.BookingQuery{
		Range:  rangeFilter,
		Status: statusFilter,
	}))
	q := "SELECT " + bookingListColumns + " FROM bookings" + where + " ORDER BY created_at DESC, id DESC"

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.Booking, 0)
	for rows.Next() {
		var b model.Booking
		if err := rows.Scan(&b.ID, &b.Reference, &b.CustomerName, &b.CustomerPhone, &b.CustomerEmail, &b.PackageID, &b.PackageName, &b.TravelDate, &b.Guests, &b.Notes, &b.Status, &b.CreatedAt, &b.AdminNoteCount, &b.LatestAdminNote); err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

func (s *Store) ListBookingsPage(query model.BookingQuery) (*model.BookingPage, error) {
	nq := model.NormalizeBookingQuery(query)
	where, args := buildBookingWhere(nq)

	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM bookings"+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	totalPages := (total + nq.PageSize - 1) / nq.PageSize
	if totalPages < 1 {
		totalPages = 1
	}
	page := nq.Page
	if page > totalPages {
		page = totalPages
	}
	offset := (page - 1) * nq.PageSize

	selectArgs := append(append([]any{}, args...), nq.PageSize, offset)
	q := "SELECT " + bookingListColumns + " FROM bookings" + where + " ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?"

	rows, err := s.db.Query(q, selectArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.Booking, 0, nq.PageSize)
	for rows.Next() {
		var b model.Booking
		if err := rows.Scan(&b.ID, &b.Reference, &b.CustomerName, &b.CustomerPhone, &b.CustomerEmail, &b.PackageID, &b.PackageName, &b.TravelDate, &b.Guests, &b.Notes, &b.Status, &b.CreatedAt, &b.AdminNoteCount, &b.LatestAdminNote); err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &model.BookingPage{
		Bookings:   list,
		Total:      total,
		Page:       page,
		PageSize:   nq.PageSize,
		TotalPages: totalPages,
	}, nil
}

func (s *Store) GetBookingByID(id int64) (*model.Booking, error) {
	var b model.Booking
	err := s.db.QueryRow(`
		SELECT id, reference, customer_name, customer_phone, customer_email, COALESCE(package_id, ''), package_name, travel_date, guests, notes, status, created_at
		FROM bookings WHERE id = ? AND deleted_at = ''`, id,
	).Scan(&b.ID, &b.Reference, &b.CustomerName, &b.CustomerPhone, &b.CustomerEmail, &b.PackageID, &b.PackageName, &b.TravelDate, &b.Guests, &b.Notes, &b.Status, &b.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	activities, err := s.listBookingActivities(id)
	if err != nil {
		return nil, err
	}
	b.Activities = activities
	for _, a := range activities {
		if a.Note != "" {
			b.AdminNoteCount++
			if b.LatestAdminNote == "" {
				b.LatestAdminNote = a.Note
			}
		}
	}
	return &b, nil
}

func (s *Store) listBookingActivities(bookingID int64) ([]model.BookingActivity, error) {
	rows, err := s.db.Query(`
		SELECT id, booking_id, author, previous_status, new_status, note, created_at
		FROM booking_activities
		WHERE booking_id = ?
		ORDER BY id DESC`, bookingID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.BookingActivity, 0)
	for rows.Next() {
		var a model.BookingActivity
		if err := rows.Scan(&a.ID, &a.BookingID, &a.Author, &a.PreviousStatus, &a.NewStatus, &a.Note, &a.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *Store) UpdateBooking(id int64, status, note, author string) (*model.Booking, error) {
	cleanStatus := strings.ToLower(strings.TrimSpace(status))
	cleanNote := strings.TrimSpace(note)
	cleanAuthor := strings.TrimSpace(author)
	if cleanAuthor == "" {
		cleanAuthor = "admin"
	}
	if len([]rune(cleanNote)) > model.MaxAdminNoteLength {
		return nil, fmt.Errorf("Admin note must be %d characters or fewer.", model.MaxAdminNoteLength)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var prevStatus string
	err = tx.QueryRow("SELECT status FROM bookings WHERE id = ? AND deleted_at = ''", id).Scan(&prevStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if cleanStatus == "" {
		cleanStatus = prevStatus
	}
	if !model.ValidBookingStatuses[cleanStatus] {
		return nil, errors.New("Status must be pending, confirmed, completed, or cancelled.")
	}

	statusChanged := cleanStatus != prevStatus
	if statusChanged {
		if _, err := tx.Exec("UPDATE bookings SET status = ? WHERE id = ? AND deleted_at = ''", cleanStatus, id); err != nil {
			return nil, err
		}
	}

	if statusChanged || cleanNote != "" {
		recPrev, recNew := "", ""
		if statusChanged {
			recPrev = prevStatus
			recNew = cleanStatus
		}
		if _, err := tx.Exec(
			`INSERT INTO booking_activities (booking_id, author, previous_status, new_status, note, created_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			id, cleanAuthor, recPrev, recNew, cleanNote, nowISO(),
		); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetBookingByID(id)
}

func (s *Store) UpdateBookingStatus(id int64, status string) (*model.Booking, error) {
	if !model.ValidBookingStatuses[strings.ToLower(strings.TrimSpace(status))] {
		return nil, errors.New("Status must be pending, confirmed, completed, or cancelled.")
	}
	return s.UpdateBooking(id, status, "", "")
}

func (s *Store) DeleteBooking(id int64, deletedBy string) error {
	cleanBy := strings.TrimSpace(deletedBy)
	if cleanBy == "" {
		cleanBy = "admin"
	}
	res, err := s.db.Exec(
		"UPDATE bookings SET deleted_at = ?, deleted_by = ? WHERE id = ? AND deleted_at = ''",
		nowISO(), cleanBy, id,
	)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (s *Store) GetDashboardStats() (*model.DashboardStats, error) {
	cutoff30d := time.Now().UTC().Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	var stats model.DashboardStats
	if err := s.db.QueryRow("SELECT COUNT(*) FROM bookings WHERE deleted_at = ''").Scan(&stats.TotalBookings); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM bookings WHERE deleted_at = '' AND created_at >= ?", cutoff30d).Scan(&stats.Last30DaysBookings); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM bookings WHERE deleted_at = '' AND status = 'pending'").Scan(&stats.PendingBookings); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM packages WHERE active = 1 AND deleted_at = ''").Scan(&stats.ActivePackages); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(`
		SELECT COUNT(DISTINCT
			CASE
				WHEN TRIM(customer_email) != '' THEN LOWER(TRIM(customer_email))
				ELSE REPLACE(REPLACE(REPLACE(REPLACE(TRIM(customer_phone), ' ', ''), '-', ''), '(', ''), ')', '')
			END
		) FROM bookings WHERE deleted_at = ''`,
	).Scan(&stats.TotalCustomers); err != nil {
		return nil, err
	}
	return &stats, nil
}
