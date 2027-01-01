package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"boat-tourism/internal/auth"
	"boat-tourism/internal/masking"
	"boat-tourism/internal/model"
	"boat-tourism/internal/notifications"
)

const maxJSONBodyBytes = 1 << 20 // 1 MB

var (
	reHTMLTitle = regexp.MustCompile(`(?is)<title>.*?</title>`)
	reHTMLDesc  = regexp.MustCompile(`(?i)<meta\s+name="description"\s+content="[^"]*"\s*/?>`)
)

type Store interface {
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

type Config struct {
	RootDir       string
	UploadsDir    string
	Store         Store
	Auth          auth.AdminAuth
	Notifications *notifications.Dispatcher
}

type Server struct {
	rootDir           string
	uploadsDir        string
	store             Store
	auth              auth.AdminAuth
	notifications     *notifications.Dispatcher
	uploadHydrator    *uploadHydrator
	loginLimiter      *auth.SlidingRateLimiter
	bookingLimiter    *auth.SlidingRateLimiter
	testNotifyLimiter *auth.SlidingRateLimiter
	mux               *http.ServeMux
}

func New(cfg Config) (*Server, error) {
	absRoot, err := filepath.Abs(cfg.RootDir)
	if err != nil {
		return nil, err
	}
	absUploads, err := filepath.Abs(cfg.UploadsDir)
	if err != nil {
		return nil, err
	}
	dispatcher := cfg.Notifications
	if dispatcher == nil {
		dispatcher = notifications.NewDispatcher()
	}
	authSvc := cfg.Auth
	if authSvc == nil {
		if repo, ok := cfg.Store.(auth.Repository); ok {
			authSvc = auth.NewService(repo)
		} else {
			authSvc = auth.NewService(nil)
		}
	}
	s := &Server{
		rootDir:           absRoot,
		uploadsDir:        absUploads,
		store:             cfg.Store,
		auth:              authSvc,
		notifications:     dispatcher,
		uploadHydrator:    newUploadHydrator(),
		loginLimiter:      auth.NewSlidingRateLimiter(10, 15*time.Minute),
		bookingLimiter:    auth.NewSlidingRateLimiter(20, 15*time.Minute),
		testNotifyLimiter: auth.NewSlidingRateLimiter(10, 15*time.Minute),
		mux:               http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) registerRoutes() {
	// Health check
	s.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	// Public API
	s.mux.HandleFunc("GET /api/site", s.handleGetSite)
	s.mux.HandleFunc("POST /api/bookings", s.handleCreateBooking)

	// Admin Auth API
	s.mux.HandleFunc("POST /api/admin/login", s.handleAdminLogin)
	s.mux.HandleFunc("POST /api/admin/logout", s.handleAdminLogout)
	s.mux.HandleFunc("GET /api/admin/me", s.handleAdminMe)

	// Protected Admin API
	s.mux.HandleFunc("GET /api/admin/dashboard", s.requireAdmin(s.handleAdminDashboard))
	s.mux.HandleFunc("GET /api/admin/bookings", s.requireAdmin(s.handleListBookings))
	s.mux.HandleFunc("GET /api/admin/bookings/{id}", s.requireAdmin(s.handleGetBooking))
	s.mux.HandleFunc("PATCH /api/admin/bookings/{id}", s.requireAdmin(s.handleUpdateBookingStatus))
	s.mux.HandleFunc("DELETE /api/admin/bookings/{id}", s.requireAdmin(s.handleDeleteBooking))

	s.mux.HandleFunc("GET /api/admin/packages", s.requireAdmin(s.handleListPackages))
	s.mux.HandleFunc("POST /api/admin/packages", s.requireAdmin(s.handleCreatePackage))
	s.mux.HandleFunc("PUT /api/admin/packages/order", s.requireAdmin(s.handleReorderPackages))
	s.mux.HandleFunc("PUT /api/admin/packages/{id}", s.requireAdmin(s.handleUpdatePackage))
	s.mux.HandleFunc("DELETE /api/admin/packages/{id}", s.requireAdmin(s.handleDeletePackage))

	s.mux.HandleFunc("GET /api/admin/photos", s.requireAdmin(s.handleListPhotos))
	s.mux.HandleFunc("POST /api/admin/photos/upload", s.requireAdmin(s.handleUploadPhoto))
	s.mux.HandleFunc("PUT /api/admin/photos/order", s.requireAdmin(s.handleReorderPhotos))
	s.mux.HandleFunc("PATCH /api/admin/photos/{id}", s.requireAdmin(s.handleUpdatePhoto))
	s.mux.HandleFunc("DELETE /api/admin/photos/{id}", s.requireAdmin(s.handleDeletePhoto))

	s.mux.HandleFunc("GET /api/admin/testimonials", s.requireAdmin(s.handleListTestimonials))
	s.mux.HandleFunc("POST /api/admin/testimonials", s.requireAdmin(s.handleCreateTestimonial))
	s.mux.HandleFunc("PUT /api/admin/testimonials/order", s.requireAdmin(s.handleReorderTestimonials))
	s.mux.HandleFunc("PUT /api/admin/testimonials/{id}", s.requireAdmin(s.handleUpdateTestimonial))
	s.mux.HandleFunc("DELETE /api/admin/testimonials/{id}", s.requireAdmin(s.handleDeleteTestimonial))

	s.mux.HandleFunc("GET /api/admin/notifications", s.requireAdmin(s.handleGetNotifications))
	s.mux.HandleFunc("POST /api/admin/notifications/{channel}/test", s.requireAdmin(s.handleTestNotification))

	s.mux.HandleFunc("GET /api/admin/settings", s.requireAdmin(s.handleGetSettings))
	s.mux.HandleFunc("PUT /api/admin/settings", s.requireAdmin(s.handleUpdateSettings))
	s.mux.HandleFunc("POST /api/admin/logo", s.requireAdmin(s.handleUploadLogo))
	s.mux.HandleFunc("POST /api/admin/password", s.requireAdmin(s.handleChangePassword))

	// Admin UI route
	s.mux.HandleFunc("GET /admin", s.handleAdminPage)
	s.mux.HandleFunc("GET /admin/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin", http.StatusFound)
	})

	// Whitelisted static files
	s.mux.HandleFunc("GET /uploads/{filename}", s.handleServeUpload)
	s.mux.HandleFunc("GET /assets/{path...}", s.handleServeAsset)
	s.mux.HandleFunc("GET /site-config.json", s.handleServeRootFile("site-config.json"))
	s.mux.HandleFunc("GET /index.html", s.handleHomePage)
	s.mux.HandleFunc("GET /{$}", s.handleHomePage)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errors.New("Request body is too large.")
		}
		if errors.Is(err, io.EOF) {
			return errors.New("Request body is required.")
		}
		return errors.New("Invalid JSON request body.")
	}
	return nil
}

type adminHandler func(w http.ResponseWriter, r *http.Request, user *model.AdminUser, rawToken string)

func (s *Server) requireAdmin(next adminHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !auth.IsSameOrigin(r) {
			writeError(w, http.StatusForbidden, "Cross-origin requests are not allowed.")
			return
		}
		rawToken := auth.ReadSessionCookie(r)
		if rawToken == "" {
			writeError(w, http.StatusUnauthorized, "Authentication required.")
			return
		}
		user, err := s.auth.GetSessionUser(rawToken)
		if err != nil {
			if errors.Is(err, model.ErrStoreUnavailable) {
				writeError(w, http.StatusServiceUnavailable, "Database is temporarily unavailable.")
				return
			}
			writeError(w, http.StatusInternalServerError, "Could not verify session.")
			return
		}
		if user == nil {
			auth.ClearSessionCookie(w, r)
			writeError(w, http.StatusUnauthorized, "Session expired. Please sign in again.")
			return
		}
		next(w, r, user, rawToken)
	}
}

func (s *Server) handleGetSite(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetPublicSiteConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load website configuration.")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) currentBusiness() model.Business {
	settings, err := s.store.GetSettings()
	if err != nil || settings == nil {
		return model.Business{}
	}
	return settings.Business
}

func (s *Server) handleCreateBooking(w http.ResponseWriter, r *http.Request) {
	if !auth.IsSameOrigin(r) {
		writeError(w, http.StatusForbidden, "Cross-origin booking requests are not allowed.")
		return
	}
	ip := auth.ClientIP(r)
	if ok, retry := s.bookingLimiter.Check(ip); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeError(w, http.StatusTooManyRequests, "Too many booking requests. Please wait a few minutes and try again.")
		return
	}
	var input model.BookingInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.bookingLimiter.Record(ip)
	booking, err := s.store.CreateBooking(input)
	if err != nil {
		if errors.Is(err, model.ErrStoreUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "Booking service is temporarily unavailable. Please contact us directly by phone or WhatsApp.")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.notifications.NotifyBookingCreated(s.currentBusiness(), *booking)
	writeJSON(w, http.StatusCreated, map[string]any{
		"reference":   booking.Reference,
		"packageName": booking.PackageName,
		"travelDate":  booking.TravelDate,
		"guests":      booking.Guests,
		"status":      booking.Status,
		"createdAt":   booking.CreatedAt,
	})
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if !auth.IsSameOrigin(r) {
		writeError(w, http.StatusForbidden, "Cross-origin login requests are not allowed.")
		return
	}
	ip := auth.ClientIP(r)
	if ok, retry := s.loginLimiter.Check(ip); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeError(w, http.StatusTooManyRequests, fmt.Sprintf("Too many login attempts. Try again in %d seconds.", retry))
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := s.auth.AuthenticateAdmin(body.Username, body.Password)
	if err != nil {
		if errors.Is(err, model.ErrStoreUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "Database is temporarily unavailable.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Could not authenticate.")
		return
	}
	if user == nil {
		s.loginLimiter.Record(ip)
		writeError(w, http.StatusUnauthorized, "Invalid username or password.")
		return
	}
	s.loginLimiter.Reset(ip)
	token, err := s.auth.CreateSession(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not create session.")
		return
	}
	auth.SetSessionCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "user": user})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if !auth.IsSameOrigin(r) {
		writeError(w, http.StatusForbidden, "Cross-origin requests are not allowed.")
		return
	}
	if raw := auth.ReadSessionCookie(r); raw != "" {
		_ = s.auth.DeleteSession(raw)
	}
	auth.ClearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminMe(w http.ResponseWriter, r *http.Request) {
	raw := auth.ReadSessionCookie(r)
	if raw == "" {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	user, err := s.auth.GetSessionUser(raw)
	if err != nil || user == nil {
		auth.ClearSessionCookie(w, r)
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "user": user})
}

func (s *Server) handleAdminDashboard(w http.ResponseWriter, r *http.Request, user *model.AdminUser, _ string) {
	stats, err := s.store.GetDashboardStats()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load dashboard stats.")
		return
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load settings.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":     user,
		"stats":    stats,
		"demo":     settings.Demo,
		"business": settings.Business,
		"labels":   settings.Labels,
		"theme":    settings.Theme,
		"features": settings.Features,
		"sections": settings.Sections,
	})
}

func (s *Server) handleListBookings(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	q := r.URL.Query()
	reveal := q.Get("reveal") == "1" || strings.EqualFold(q.Get("reveal"), "true")
	lastVal, _ := strconv.Atoi(strings.TrimSpace(q.Get("lastValue")))
	pageNum, _ := strconv.Atoi(strings.TrimSpace(q.Get("page")))
	pageSize, _ := strconv.Atoi(strings.TrimSpace(q.Get("pageSize")))

	query := model.NormalizeBookingQuery(model.BookingQuery{
		Range:        q.Get("range"),
		LastValue:    lastVal,
		LastUnit:     q.Get("lastUnit"),
		From:         q.Get("from"),
		To:           q.Get("to"),
		TripRange:    q.Get("tripRange"),
		TripFrom:     q.Get("tripFrom"),
		TripTo:       q.Get("tripTo"),
		Status:       q.Get("status"),
		Search:       q.Get("q"),
		SearchMasked: !reveal,
		Page:         pageNum,
		PageSize:     pageSize,
	})

	result, err := s.store.ListBookingsPage(query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load bookings.")
		return
	}
	stats, err := s.store.GetDashboardStats()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load stats.")
		return
	}
	out := make([]model.AdminBookingView, 0, len(result.Bookings))
	for _, row := range result.Bookings {
		out = append(out, masking.FormatBookingForAdmin(row, reveal))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"range":     query.Range,
		"tripRange": query.TripRange,
		"masked":    !reveal,
		"stats":     stats,
		"bookings":  out,
		"pagination": map[string]any{
			"page":       result.Page,
			"pageSize":   result.PageSize,
			"total":      result.Total,
			"totalPages": result.TotalPages,
		},
	})
}

func (s *Server) handleGetBooking(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "Invalid booking ID.")
		return
	}
	reveal := r.URL.Query().Get("reveal") == "1" || strings.EqualFold(r.URL.Query().Get("reveal"), "true")
	row, err := s.store.GetBookingByID(id)
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Booking not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load booking.")
		return
	}
	writeJSON(w, http.StatusOK, masking.FormatBookingForAdmin(*row, reveal))
}

func adminUsername(user *model.AdminUser) string {
	if user != nil && strings.TrimSpace(user.Username) != "" {
		return strings.TrimSpace(user.Username)
	}
	return "admin"
}

func (s *Server) handleUpdateBookingStatus(w http.ResponseWriter, r *http.Request, user *model.AdminUser, _ string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "Invalid booking ID.")
		return
	}
	var body struct {
		Status string `json:"status"`
		Note   string `json:"note"`
		Reveal bool   `json:"reveal"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	prev, err := s.store.GetBookingByID(id)
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Booking not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load booking.")
		return
	}
	row, err := s.store.UpdateBooking(id, body.Status, body.Note, adminUsername(user))
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Booking not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if row.Status != prev.Status {
		s.notifications.NotifyBookingStatusUpdated(s.currentBusiness(), *row, prev.Status)
	}
	writeJSON(w, http.StatusOK, masking.FormatBookingForAdmin(*row, body.Reveal))
}

func (s *Server) handleDeleteBooking(w http.ResponseWriter, r *http.Request, user *model.AdminUser, _ string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "Invalid booking ID.")
		return
	}
	existing, err := s.store.GetBookingByID(id)
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Booking not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load booking.")
		return
	}
	err = s.store.DeleteBooking(id, adminUsername(user))
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Booking not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not delete booking.")
		return
	}
	s.notifications.NotifyBookingDeleted(s.currentBusiness(), *existing)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListPackages(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	packages, err := s.store.ListPackages(false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load packages.")
		return
	}
	photos, err := s.store.ListPhotos()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load photos.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"packages": packages, "photos": photos})
}

func (s *Server) handleCreatePackage(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	var input model.Package
	input.Active = true
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pkg, err := s.store.UpsertPackage("", input)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, pkg)
}

func (s *Server) handleUpdatePackage(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	id := r.PathValue("id")
	var input model.Package
	input.Active = true
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pkg, err := s.store.UpsertPackage(id, input)
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Package not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pkg)
}

func (s *Server) handleReorderPackages(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	packages, err := s.store.ReorderPackages(body.IDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"packages": packages})
}

func (s *Server) handleDeletePackage(w http.ResponseWriter, r *http.Request, user *model.AdminUser, _ string) {
	err := s.store.DeletePackage(r.PathValue("id"), adminUsername(user))
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Package not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListPhotos(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	photos, err := s.store.ListPhotos()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load photos.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"photos": photos})
}

func (s *Server) handleUploadPhoto(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	q := r.URL.Query()
	alt := strings.TrimSpace(q.Get("alt"))
	if alt == "" {
		alt = "Website photo"
	}
	folder := strings.TrimSpace(q.Get("folder"))
	if folder == "" {
		folder = "home"
	}
	category := strings.TrimSpace(q.Get("category"))
	enabled := q.Get("enabled") != "0" && !strings.EqualFold(q.Get("enabled"), "false")

	asset, src, status, err := parseImageUpload(w, r)
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	if err := s.persistMediaWithPreview(asset); err != nil {
		if errors.Is(err, model.ErrStoreUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "Database is temporarily unavailable. Please try again.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Could not save uploaded image.")
		return
	}
	photo, err := s.store.AddPhoto(src, alt, folder, category, enabled)
	if err != nil {
		s.deleteMediaWithPreview(src)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, photo)
}

func (s *Server) handleUpdatePhoto(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	var body struct {
		Alt      *string `json:"alt"`
		Folder   *string `json:"folder"`
		Category *string `json:"category"`
		Enabled  *bool   `json:"enabled"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	photo, err := s.store.UpdatePhoto(r.PathValue("id"), body.Alt, body.Folder, body.Category, body.Enabled)
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Photo not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, photo)
}

func (s *Server) handleReorderPhotos(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	photos, err := s.store.ReorderPhotos(body.IDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"photos": photos})
}

func (s *Server) handleDeletePhoto(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	removed, err := s.store.DeletePhoto(r.PathValue("id"))
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Photo not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.deleteMediaWithPreview(removed.Src)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListTestimonials(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	testimonials, err := s.store.ListTestimonials(false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load testimonials.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"testimonials": testimonials})
}

func (s *Server) handleCreateTestimonial(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	var body model.Testimonial
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := s.store.UpsertTestimonial("", body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleUpdateTestimonial(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	var body model.Testimonial
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := s.store.UpsertTestimonial(r.PathValue("id"), body)
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Testimonial not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleReorderTestimonials(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	testimonials, err := s.store.ReorderTestimonials(body.IDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"testimonials": testimonials})
}

func (s *Server) handleDeleteTestimonial(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	err := s.store.DeleteTestimonial(r.PathValue("id"))
	if errors.Is(err, model.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Testimonial not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	settings, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	var payload model.SettingsPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	settings, err := s.store.UpdateSettings(payload)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleUploadLogo(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	asset, src, status, err := parseImageUpload(w, r)
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	if err := s.persistMediaWithPreview(asset); err != nil {
		if errors.Is(err, model.ErrStoreUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "Database is temporarily unavailable. Please try again.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Could not save uploaded logo.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"logoUrl": src})
}

func (s *Server) persistMediaWithPreview(asset model.MediaAsset) error {
	if err := s.store.SaveMediaAsset(asset); err != nil {
		return err
	}
	if err := writeLocalUploadFile(s.uploadsDir, asset.Filename, asset.Data); err != nil {
		log.Printf("WARN: could not cache uploaded media %s locally (%v); image remains persisted in database", asset.Filename, err)
	}
	if preview, ok := buildPreviewAsset(asset); ok {
		if err := s.store.SaveMediaAsset(preview); err != nil {
			log.Printf("WARN: could not save preview asset %s to database (%v)", preview.Filename, err)
		}
		if err := writeLocalUploadFile(s.uploadsDir, preview.Filename, preview.Data); err != nil {
			log.Printf("WARN: could not cache preview asset %s locally (%v)", preview.Filename, err)
		}
	}
	return nil
}

func (s *Server) deleteMediaWithPreview(src string) {
	removeUploadedFile(src, s.uploadsDir)
	name, ok := uploadFilenameFromSrc(src)
	if !ok {
		return
	}
	if err := s.store.DeleteMediaAsset(name); err != nil {
		log.Printf("WARN: could not remove media asset %s from database: %v", name, err)
	}
	if previewName, err := model.PreviewMediaFilename(name); err == nil {
		if err := s.store.DeleteMediaAsset(previewName); err != nil {
			log.Printf("WARN: could not remove preview asset %s from database: %v", previewName, err)
		}
	}
}

func (s *Server) handleGetNotifications(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	settings, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load notification settings.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"channels": s.notifications.Statuses(settings.Business),
	})
}

func (s *Server) handleTestNotification(w http.ResponseWriter, r *http.Request, _ *model.AdminUser, _ string) {
	channelID := strings.ToLower(strings.TrimSpace(r.PathValue("channel")))
	if _, ok := s.notifications.Channel(channelID); !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("Unknown notification channel %q.", channelID))
		return
	}
	limitKey := channelID + ":" + auth.ClientIP(r)
	if ok, retry := s.testNotifyLimiter.Check(limitKey); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeError(w, http.StatusTooManyRequests, fmt.Sprintf("Too many test notification attempts. Try again in %d seconds.", retry))
		return
	}
	var body struct {
		To string `json:"to"`
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeError(w, http.StatusBadRequest, "Request body is too large.")
				return
			}
			writeError(w, http.StatusBadRequest, "Invalid JSON request body.")
			return
		}
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load settings.")
		return
	}
	st, recipient, err := s.notifications.SendTest(r.Context(), channelID, settings.Business, strings.TrimSpace(body.To))
	if err != nil {
		switch {
		case errors.Is(err, notifications.ErrChannelNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, notifications.ErrChannelUnavailable), errors.Is(err, notifications.ErrInvalidRecipient):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.testNotifyLimiter.Record(limitKey)
			writeError(w, http.StatusBadGateway, err.Error())
		}
		return
	}
	s.testNotifyLimiter.Record(limitKey)
	providerLabel := st.ProviderLabel
	if providerLabel == "" {
		providerLabel = st.Provider
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"channel":   st.ID,
		"recipient": recipient,
		"provider":  st.Provider,
		"message":   fmt.Sprintf("Test %s notification sent to %s via %s.", st.Name, recipient, providerLabel),
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, user *model.AdminUser, rawToken string) {
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.auth.ChangeAdminPassword(user.ID, body.CurrentPassword, body.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.auth.DeleteOtherSessions(user.ID, rawToken)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleHomePage(w http.ResponseWriter, r *http.Request) {
	s.serveBrandedHTML(w, r, "index.html", false)
}

func (s *Server) handleAdminPage(w http.ResponseWriter, r *http.Request) {
	s.serveBrandedHTML(w, r, "admin.html", true)
}

func (s *Server) serveBrandedHTML(w http.ResponseWriter, r *http.Request, filename string, isAdmin bool) {
	w.Header().Set("Cache-Control", "no-store")
	realBase, err := filepath.EvalSymlinks(s.rootDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	realTarget, err := filepath.EvalSymlinks(filepath.Join(s.rootDir, filename))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !strings.HasPrefix(realTarget, realBase+string(filepath.Separator)) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	raw, err := os.ReadFile(realTarget)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	doc := string(raw)
	if settings, sErr := s.store.GetSettings(); sErr == nil && settings != nil {
		name := strings.TrimSpace(settings.Business.Name)
		region := strings.TrimSpace(settings.Business.Region)
		desc := strings.TrimSpace(settings.Business.Description)
		var title string
		if isAdmin {
			if name != "" {
				title = "Admin Dashboard | " + name
			}
		} else {
			if name != "" && region != "" {
				title = name + " | " + region
			} else if name != "" {
				title = name
			}
		}
		if title != "" {
			escapedTitle := "<title>" + html.EscapeString(title) + "</title>"
			doc = reHTMLTitle.ReplaceAllLiteralString(doc, escapedTitle)
		}
		if !isAdmin && desc != "" {
			escapedDesc := `<meta name="description" content="` + html.EscapeString(desc) + `">`
			doc = reHTMLDesc.ReplaceAllLiteralString(doc, escapedDesc)
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, doc)
	}
}

func (s *Server) handleServeRootFile(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		s.serveVerifiedFile(w, r, filepath.Join(s.rootDir, name), s.rootDir)
	}
}

func (s *Server) handleServeAsset(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if rel == "" || strings.Contains(rel, "\x00") {
		http.NotFound(w, r)
		return
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
	}
	assetsDir := filepath.Join(s.rootDir, "assets")
	target := filepath.Join(assetsDir, filepath.FromSlash(rel))
	w.Header().Set("Cache-Control", "no-store")
	s.serveVerifiedFile(w, r, target, assetsDir)
}

func (s *Server) handleServeUpload(w http.ResponseWriter, r *http.Request) {
	name, err := model.ValidateMediaFilename(r.PathValue("filename"))
	if err != nil || model.IsPreviewMediaFilename(name) {
		http.NotFound(w, r)
		return
	}

	variant := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("variant")))
	if variant != "" && variant != "preview" {
		http.Error(w, "Invalid image variant.", http.StatusBadRequest)
		return
	}

	targetName := name
	if variant == "preview" {
		previewName, pErr := model.PreviewMediaFilename(name)
		if pErr != nil {
			http.NotFound(w, r)
			return
		}
		targetName = previewName
	}

	// Fast path: serve from local disk cache without hitting the database.
	if localPath, ok := resolveLocalUploadPath(s.uploadsDir, targetName); ok {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		if ct := detectLocalImageContentType(localPath); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		http.ServeFile(w, r, localPath)
		return
	}

	// Cache miss (e.g., after Render redeploy or on a fresh instance): fetch from
	// database once and re-hydrate local disk for subsequent requests.
	asset, err := s.uploadHydrator.do(targetName, func() (*model.MediaAsset, error) {
		if localPath, ok := resolveLocalUploadPath(s.uploadsDir, targetName); ok {
			data, readErr := os.ReadFile(localPath)
			if readErr == nil && len(data) > 0 {
				return &model.MediaAsset{
					Filename:    targetName,
					ContentType: detectLocalImageContentType(localPath),
					Data:        data,
					SizeBytes:   int64(len(data)),
				}, nil
			}
		}

		fetched, dbErr := s.store.GetMediaAsset(targetName)
		if dbErr == nil {
			if cacheErr := writeLocalUploadFile(s.uploadsDir, targetName, fetched.Data); cacheErr != nil {
				log.Printf("WARN: could not hydrate media asset %s to local disk (%v); serving directly from database", targetName, cacheErr)
			}
			return fetched, nil
		}
		if variant != "preview" || !errors.Is(dbErr, model.ErrNotFound) {
			return nil, dbErr
		}

		// Preview not persisted yet (e.g., legacy upload created before preview support):
		// load the original, generate its preview once, persist + cache it, and serve.
		orig, origErr := s.loadOriginalMediaAsset(name)
		if origErr != nil {
			return nil, origErr
		}
		if preview, ok := buildPreviewAsset(*orig); ok {
			if saveErr := s.store.SaveMediaAsset(preview); saveErr != nil {
				log.Printf("WARN: could not persist lazily generated preview %s (%v)", preview.Filename, saveErr)
			}
			if cacheErr := writeLocalUploadFile(s.uploadsDir, preview.Filename, preview.Data); cacheErr != nil {
				log.Printf("WARN: could not cache lazily generated preview %s locally (%v)", preview.Filename, cacheErr)
			}
			return &preview, nil
		}
		return orig, nil
	})
	if errors.Is(err, model.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if errors.Is(err, model.ErrStoreUnavailable) {
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return
	}
	if err != nil {
		http.Error(w, "Could not load image.", http.StatusInternalServerError)
		return
	}

	ct := asset.ContentType
	if ct == "" {
		_, ct = detectImageExt(asset.Data)
	}
	if ct == "" {
		ct = contentTypeForExt(filepath.Ext(name))
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	var modTime time.Time
	if asset.CreatedAt != "" {
		if parsed, parseErr := time.Parse(time.RFC3339, asset.CreatedAt); parseErr == nil {
			modTime = parsed
		}
	}
	http.ServeContent(w, r, targetName, modTime, bytes.NewReader(asset.Data))
}

func (s *Server) loadOriginalMediaAsset(name string) (*model.MediaAsset, error) {
	if localPath, ok := resolveLocalUploadPath(s.uploadsDir, name); ok {
		data, err := os.ReadFile(localPath)
		if err == nil && len(data) > 0 {
			return &model.MediaAsset{
				Filename:    name,
				ContentType: detectLocalImageContentType(localPath),
				Data:        data,
				SizeBytes:   int64(len(data)),
			}, nil
		}
	}
	fetched, err := s.store.GetMediaAsset(name)
	if err != nil {
		return nil, err
	}
	if cacheErr := writeLocalUploadFile(s.uploadsDir, name, fetched.Data); cacheErr != nil {
		log.Printf("WARN: could not hydrate media asset %s to local disk (%v)", name, cacheErr)
	}
	return fetched, nil
}

func (s *Server) serveVerifiedFile(w http.ResponseWriter, r *http.Request, targetPath, allowedBase string) {
	realBase, err := filepath.EvalSymlinks(allowedBase)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	realTarget, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !strings.HasPrefix(realTarget, realBase+string(filepath.Separator)) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	info, err := os.Stat(realTarget)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if ct := contentTypeForExt(filepath.Ext(realTarget)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	http.ServeFile(w, r, realTarget)
}

func contentTypeForExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return mime.TypeByExtension(ext)
	}
}
