package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"boat-tourism/internal/auth"
	"boat-tourism/internal/cache"
	"boat-tourism/internal/model"
	"boat-tourism/internal/notifications"
	"boat-tourism/internal/notifications/email"
	"boat-tourism/internal/notifications/whatsapp"
	"boat-tourism/internal/store/sqlite"
)

// minimal 1x1 PNG bytes for upload testing
var tinyPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
	0xDE, 0x00, 0x00, 0x00, 0x0C, 0x49, 0x44, 0x41,
	0x54, 0x08, 0xD7, 0x63, 0xF8, 0xCF, 0xC0, 0x00,
	0x00, 0x03, 0x01, 0x01, 0x00, 0x18, 0xDD, 0x8D,
	0xB0, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4E,
	0x44, 0xAE, 0x42, 0x60, 0x82,
}

func newTestServer(t *testing.T) (*httptest.Server, *http.Client) {
	t.Helper()
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	st, err := sqlite.New(sqlite.WithDBPath(filepath.Join(dir, "test.db")), sqlite.WithSeedConfigPath(filepath.Join(staticRoot, "site-config.json")))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	authSvc := auth.NewService(st)
	if _, _, err := authSvc.EnsureAdminUser("admin", "AdminSecret123!", false); err != nil {
		t.Fatalf("bootstrap admin: %v", err)
	}

	srv, err := New(Config{
		Store:      st,
		Auth:       authSvc,
		RootDir:    staticRoot,
		UploadsDir: filepath.Join(dir, "uploads"),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return ts, client
}

func doJSON(t *testing.T, client *http.Client, method, url string, body any, origin string) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		r = bytes.NewReader(buf)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func TestPublicRoutesAndStaticWhitelist(t *testing.T) {
	ts, client := newTestServer(t)

	resp, _ := doJSON(t, client, http.MethodGet, ts.URL+"/api/health", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing security header")
	}

	resp, body := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "packages") {
		t.Fatalf("site config failed: %d", resp.StatusCode)
	}

	resp, _ = doJSON(t, client, http.MethodGet, ts.URL+"/admin/", nil, "")
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/admin" {
		t.Fatalf("/admin/ should redirect to /admin, got %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, _ = doJSON(t, client, http.MethodGet, ts.URL+"/admin", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/admin status = %d", resp.StatusCode)
	}

	// Non-whitelisted repo/source files must never be served
	for _, forbidden := range []string{"/go.mod", "/cmd/server/main.go", "/render.yaml", "/service-config.json", "/data/test.db", "/secret"} {
		resp, _ = doJSON(t, client, http.MethodGet, ts.URL+forbidden, nil, "")
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("expected 404 for %s, got %d", forbidden, resp.StatusCode)
		}
	}
	// Path traversal attempt is redirected/normalized and never returns 200
	resp, _ = doJSON(t, client, http.MethodGet, ts.URL+"/assets/../../go.mod", nil, "")
	if resp.StatusCode == http.StatusOK {
		t.Errorf("expected traversal to be blocked, got 200")
	}
}

func TestBookingCreationAndAdminMaskingLifecycle(t *testing.T) {
	ts, client := newTestServer(t)

	// Unauthenticated admin request fails with 401
	resp, _ := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", resp.StatusCode)
	}

	// Cross-origin booking POST blocked by CSRF check
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/bookings", map[string]any{
		"customerName": "Test Guest", "customerPhone": "+91 98765 43210", "travelDate": "2026-09-01", "guests": 2,
	}, "https://evil.example")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-origin POST, got %d", resp.StatusCode)
	}

	// Same-origin booking creation succeeds
	resp, body := doJSON(t, client, http.MethodPost, ts.URL+"/api/bookings", map[string]any{
		"customerName":  "Rohan Verma",
		"customerPhone": "+91 99887 76655",
		"customerEmail": "rohan.verma@example.com",
		"travelDate":    "2026-09-01",
		"guests":        5,
		"notes":         "Vegetarian lunch",
	}, ts.URL)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 booking create, got %d: %s", resp.StatusCode, string(body))
	}

	// Admin login (wrong password -> 401, right password -> 200)
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "wrong-password",
	}, ts.URL)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad password, got %d", resp.StatusCode)
	}

	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 login, got %d", resp.StatusCode)
	}

	// Default bookings list MUST mask PII server-side
	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?range=30d", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bookings list status = %d", resp.StatusCode)
	}
	rawStr := string(body)
	if strings.Contains(rawStr, "Rohan Verma") || strings.Contains(rawStr, "99887") || strings.Contains(rawStr, "rohan.verma@example.com") {
		t.Fatalf("default bookings response leaked unmasked PII: %s", rawStr)
	}
	if !strings.Contains(rawStr, "R**** V****") || !strings.Contains(rawStr, "+91 ******6655") || !strings.Contains(rawStr, "r***@e***.com") {
		t.Fatalf("expected masked PII in response: %s", rawStr)
	}

	var listRes struct {
		Bookings []struct {
			ID int64 `json:"id"`
		} `json:"bookings"`
	}
	_ = json.Unmarshal(body, &listRes)
	if len(listRes.Bookings) != 1 {
		t.Fatalf("expected 1 booking, got %d", len(listRes.Bookings))
	}

	// Explicit reveal=1 returns unmasked customer details
	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings/1?reveal=1", nil, "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Rohan Verma") {
		t.Fatalf("expected revealed details on ?reveal=1, got %d %s", resp.StatusCode, string(body))
	}

	// Photo upload: reject non-image payload, accept real PNG
	badReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/photos/upload?alt=bad&folder=home", strings.NewReader("not an image"))
	badReq.Header.Set("Origin", ts.URL)
	badResp, err := client.Do(badReq)
	if err != nil {
		t.Fatalf("bad upload: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-image upload, got %d", badResp.StatusCode)
	}

	goodReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/photos/upload?alt=River+View&folder=home&enabled=true", bytes.NewReader(tinyPNG))
	goodReq.Header.Set("Origin", ts.URL)
	goodReq.Header.Set("Content-Type", "image/png")
	goodResp, err := client.Do(goodReq)
	if err != nil {
		t.Fatalf("good upload: %v", err)
	}
	uploadBody, _ := io.ReadAll(goodResp.Body)
	goodResp.Body.Close()
	if goodResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for PNG upload, got %d: %s", goodResp.StatusCode, string(uploadBody))
	}
	var photo struct {
		ID  string `json:"id"`
		Src string `json:"src"`
	}
	_ = json.Unmarshal(uploadBody, &photo)

	// Uploaded image is served back cleanly
	imgResp, _ := doJSON(t, client, http.MethodGet, ts.URL+"/"+photo.Src, nil, "")
	if imgResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 serving uploaded photo /%s, got %d", photo.Src, imgResp.StatusCode)
	}

	// Standalone testimonials CRUD & active filtering on /api/site
	createTResp, createTBody := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/testimonials", map[string]any{
		"quote":  "Unforgettable sunset drift across the river.",
		"author": "Priya K.",
		"meta":   "Evening Boat · Visakhapatnam",
		"rating": 4,
		"active": true,
	}, ts.URL)
	if createTResp.StatusCode != http.StatusCreated || !strings.Contains(string(createTBody), "Priya K.") {
		t.Fatalf("expected 201 creating testimonial, got %d: %s", createTResp.StatusCode, string(createTBody))
	}
	var createdTestimonial struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(createTBody, &createdTestimonial)

	siteResp, siteBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if siteResp.StatusCode != http.StatusOK || !strings.Contains(string(siteBody), "Unforgettable sunset drift across the river.") {
		t.Fatalf("expected created testimonial in /api/site, got %d", siteResp.StatusCode)
	}

	// Hide testimonial via PUT and verify omitted from /api/site
	hideResp, _ := doJSON(t, client, http.MethodPut, ts.URL+"/api/admin/testimonials/"+createdTestimonial.ID, map[string]any{
		"quote":  "Unforgettable sunset drift across the river.",
		"author": "Priya K.",
		"meta":   "Evening Boat · Visakhapatnam",
		"rating": 4,
		"active": false,
	}, ts.URL)
	if hideResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 hiding testimonial, got %d", hideResp.StatusCode)
	}
	_, siteBodyAfterHide := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if strings.Contains(string(siteBodyAfterHide), "Unforgettable sunset drift across the river.") {
		t.Fatalf("hidden testimonial should not appear in /api/site")
	}

	// Reject invalid testimonial rating
	badTResp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/testimonials", map[string]any{
		"quote":  "Great ride",
		"rating": 7,
		"active": true,
	}, ts.URL)
	if badTResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid testimonial rating, got %d", badTResp.StatusCode)
	}

	// Delete created testimonial
	delTResp, _ := doJSON(t, client, http.MethodDelete, ts.URL+"/api/admin/testimonials/"+createdTestimonial.ID, nil, ts.URL)
	if delTResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting testimonial, got %d", delTResp.StatusCode)
	}

	// Admin create package with packageType, persons, imageUrl, and highlights
	pkgResp, pkgBody := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/packages", map[string]any{
		"name":        "Riverside Camp Retreat",
		"packageType": "accommodation",
		"persons":     2,
		"duration":    "2 Days",
		"imageUrl":    "https://images.example.com/camp.jpg",
		"pricing":     []map[string]string{{"label": "Couple", "price": "₹6,500"}},
		"highlights":  []string{"Riverside tent stay", "All village meals included"},
		"active":      true,
	}, ts.URL)
	if pkgResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating package with external URL, got %d: %s", pkgResp.StatusCode, string(pkgBody))
	}
	if !strings.Contains(string(pkgBody), `"packageType":"accommodation"`) || !strings.Contains(string(pkgBody), `"persons":2`) {
		t.Fatalf("unexpected package response: %s", string(pkgBody))
	}

	// Reject non-HTTPS imageUrl on package create
	badPkgResp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/packages", map[string]any{
		"name":     "Unsafe URL Trip",
		"duration": "1 Day",
		"imageUrl": "http://insecure.example/img.jpg",
	}, ts.URL)
	if badPkgResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for http:// imageUrl, got %d", badPkgResp.StatusCode)
	}

	// Upload custom logo image via POST /api/admin/logo
	logoReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/logo", bytes.NewReader(tinyPNG))
	logoReq.Header.Set("Origin", ts.URL)
	logoReq.Header.Set("Content-Type", "image/png")
	logoResp, err := client.Do(logoReq)
	if err != nil {
		t.Fatalf("logo upload: %v", err)
	}
	logoBody, _ := io.ReadAll(logoResp.Body)
	logoResp.Body.Close()
	if logoResp.StatusCode != http.StatusCreated || !strings.Contains(string(logoBody), `"logoUrl":"uploads/`) {
		t.Fatalf("expected 201 for logo upload, got %d: %s", logoResp.StatusCode, string(logoBody))
	}

	// Update theme, features, and sections via PUT /api/admin/settings and verify on GET /api/site
	_, curSettingsBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/settings", nil, "")
	var curSettings map[string]any
	_ = json.Unmarshal(curSettingsBody, &curSettings)
	curBiz := curSettings["business"].(map[string]any)
	curBiz["logoIcon"] = "sparkles"
	updResp, updBody := doJSON(t, client, http.MethodPut, ts.URL+"/api/admin/settings", map[string]any{
		"demo":     false,
		"business": curBiz,
		"theme": map[string]any{
			"preset":      "royal-maroon",
			"primary":     "#7a1f3d",
			"primaryDark": "#4f1227",
			"header":      "#5a152c",
			"background":  "#fcf8f4",
			"buttonBg":    "#f6e6c8",
			"accent":      "#f2d2db",
			"ink":         "#2a141b",
		},
		"features": map[string]any{
			"showPricesInPackages": true,
			"showPricesInBooking":  false,
			"priceHiddenText":      "Custom quote on request",
			"bookingDateLabel":     "Event date",
			"bookingGuestsLabel":   "Expected guests",
			"bookingMaxGuests":     1000,
			"bookingNotesHint":     "Venue and decor theme",
			"bookingSubmitLabel":   "Request event quote",
			"bookingVenueEnabled":  true,
			"bookingVenueLabel":    "Event venue",
			"packageCategories": []map[string]string{
				{"value": "wedding-decor", "label": "Wedding Decor"},
				{"value": "corporate", "label": "Corporate Events"},
			},
		},
		"sections": []map[string]any{
			{"id": "home", "type": "hero", "enabled": true, "showInNav": true, "navLabel": "Home"},
			{"id": "packages", "type": "packages", "enabled": true, "showInNav": true, "navLabel": "Decor Packages"},
			{"id": "booking", "type": "booking", "enabled": true, "showInNav": true, "navLabel": "Enquire"},
			{"id": "gallery", "type": "gallery", "enabled": true, "showInNav": true, "navLabel": "Portfolio"},
			{
				"id": "amenities", "type": "info", "panel": "shared/info", "enabled": true, "showInNav": true, "navLabel": "Amenities",
				"config": map[string]any{
					"eyebrow": "VENUE HIGHLIGHTS",
					"title":   "Everything included.",
					"items":   []map[string]string{{"title": "Power backup", "detail": "24/7 generator support."}},
				},
			},
			{"id": "contact", "type": "contact", "enabled": true, "showInNav": true, "navLabel": "Contact"},
		},
	}, ts.URL)
	if updResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating custom settings, got %d: %s", updResp.StatusCode, string(updBody))
	}
	_, pubAfterCustom := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if !strings.Contains(string(pubAfterCustom), `"primary":"#7a1f3d"`) || !strings.Contains(string(pubAfterCustom), `"showPricesInBooking":false`) || !strings.Contains(string(pubAfterCustom), `"bookingMaxGuests":1000`) || !strings.Contains(string(pubAfterCustom), `"panel":"shared/info"`) {
		t.Fatalf("expected updated theme/features/info section in /api/site, got: %s", string(pubAfterCustom))
	}

	// Logout invalidates session
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/logout", nil, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout failed: %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", resp.StatusCode)
	}
}

func TestServerWithCacheLayerEnabledAndDisabled(t *testing.T) {
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	base, err := sqlite.New(sqlite.WithDBPath(filepath.Join(dir, "cached.db")), sqlite.WithSeedConfigPath(filepath.Join(staticRoot, "site-config.json")))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = base.Close() })
	authSvc := auth.NewService(base)
	if _, _, err := authSvc.EnsureAdminUser("admin", "AdminSecret123!", false); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}

	// Enabled cache layer: repeated GET /api/site serves from cache and invalidates on admin edit
	wrapped := cache.WrapStore(base, cache.Config{Enabled: true, TTL: 10 * time.Minute})
	cs, ok := wrapped.(*cache.CachedStore)
	if !ok {
		t.Fatalf("expected *cache.CachedStore when enabled")
	}

	srv, err := New(Config{
		Store:      wrapped,
		Auth:       authSvc,
		RootDir:    staticRoot,
		UploadsDir: filepath.Join(dir, "uploads"),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// First GET /api/site -> cache miss, populates cache; next 2 -> cache hits
	for i := 0; i < 3; i++ {
		resp, body := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "River") {
			t.Fatalf("GET /api/site call %d failed: %d", i, resp.StatusCode)
		}
	}
	st := cs.Cache().Stats()
	if st.Misses != 1 || st.Hits != 2 {
		t.Fatalf("expected 1 miss and 2 hits after 3 /api/site calls, got %+v", st)
	}

	// Login + update business settings -> must immediately invalidate cached /api/site
	resp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}
	resp, body := doJSON(t, client, http.MethodPut, ts.URL+"/api/admin/settings", map[string]any{
		"business": map[string]any{
			"name":        "Cached River Tours",
			"village":     "Kovvur",
			"region":      "Godavari Valley",
			"tagline":     "Scenic village boat cruises",
			"description": "Guided river cruises and village stays.",
			"address":     "Main Boat Jetty, Kovvur",
			"hours":       "Daily 6:00 AM - 7:00 PM",
			"phone":       "+91 98765 43210",
			"whatsapp":    "919876543210",
			"email":       "bookings@riverandreed.in",
		},
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update settings failed: %d %s", resp.StatusCode, string(body))
	}

	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Cached River Tours") {
		t.Fatalf("expected fresh business name after cache invalidation, got %d %s", resp.StatusCode, string(body))
	}

	// Disabled cache layer: WrapStore returns raw *store.Store directly
	unwrapped := cache.WrapStore(base, cache.Config{Enabled: false, TTL: 10 * time.Minute})
	if unwrapped != base {
		t.Fatalf("expected WrapStore with Enabled=false to return raw store")
	}
}

func TestServerDefaultJSONFallbackWhenDBClosedAndCacheEmpty(t *testing.T) {
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	seedPath := filepath.Join(staticRoot, "site-config.json")
	base, err := sqlite.New(sqlite.WithDBPath(filepath.Join(dir, "fallback.db")), sqlite.WithSeedConfigPath(seedPath))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	authSvc := auth.NewService(base)
	if _, _, err := authSvc.EnsureAdminUser("admin", "AdminSecret123!", false); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}

	cached := cache.WrapStore(base, cache.Config{Enabled: true, TTL: 10 * time.Minute}).(*cache.CachedStore)
	repo, err := cache.WrapWithFallback(cached, cache.FallbackConfig{Enabled: true, File: seedPath})
	if err != nil {
		t.Fatalf("wrap with fallback: %v", err)
	}

	srv, err := New(Config{
		Store:      repo,
		Auth:       authSvc,
		RootDir:    staticRoot,
		UploadsDir: filepath.Join(dir, "uploads"),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// Update business name in DB, then fetch /api/site to populate the cache
	resp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}
	resp, body := doJSON(t, client, http.MethodPut, ts.URL+"/api/admin/settings", map[string]any{
		"business": map[string]any{
			"name":        "Live DB Boat Co",
			"village":     "Kovvur",
			"region":      "Godavari Valley",
			"tagline":     "Scenic village boat cruises",
			"description": "Guided river cruises.",
			"address":     "Main Jetty",
			"hours":       "Daily 6 AM - 7 PM",
			"phone":       "+91 98765 43210",
			"email":       "bookings@riverandreed.in",
		},
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update settings failed: %d %s", resp.StatusCode, string(body))
	}

	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Live DB Boat Co") {
		t.Fatalf("expected live DB name before outage, got %d %s", resp.StatusCode, string(body))
	}

	// Simulate DB failure by closing SQLite
	_ = base.Close()

	// While cache is warm, GET /api/site still serves cached DB data
	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Live DB Boat Co") {
		t.Fatalf("expected cached DB name while cache warm, got %d %s", resp.StatusCode, string(body))
	}

	// Once cache is empty while DB is down, GET /api/site serves default JSON from site-config.json
	expectedDefault, err := cache.LoadDefaultSiteConfig(seedPath)
	if err != nil {
		t.Fatalf("load expected default config: %v", err)
	}
	cached.Cache().Clear()
	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 default JSON fallback when DB down and cache empty, got %d %s", resp.StatusCode, string(body))
	}
	var fallbackSite model.SiteConfig
	if err := json.Unmarshal(body, &fallbackSite); err != nil {
		t.Fatalf("decode fallback site json: %v", err)
	}
	if fallbackSite.Business.Name != expectedDefault.Business.Name || len(fallbackSite.Packages) == 0 || len(fallbackSite.Photos) == 0 || len(fallbackSite.Testimonials) == 0 {
		t.Fatalf("unexpected fallback site config: %+v", fallbackSite.Business)
	}

	// Degraded startup (no DB at all): GET /api/site serves default JSON, POST /api/bookings returns 503
	degradedRepo, err := cache.WrapWithFallback(nil, cache.FallbackConfig{Enabled: true, File: seedPath})
	if err != nil {
		t.Fatalf("degraded fallback: %v", err)
	}
	degradedSrv, err := New(Config{
		Store:      degradedRepo,
		RootDir:    staticRoot,
		UploadsDir: filepath.Join(dir, "uploads2"),
	})
	if err != nil {
		t.Fatalf("degraded server: %v", err)
	}
	dts := httptest.NewServer(degradedSrv)
	t.Cleanup(dts.Close)

	resp, body = doJSON(t, client, http.MethodGet, dts.URL+"/api/site", nil, "")
	var degradedSite model.SiteConfig
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &degradedSite) != nil || degradedSite.Business.Name != expectedDefault.Business.Name {
		t.Fatalf("degraded GET /api/site failed: %d %s", resp.StatusCode, string(body))
	}
	resp, _ = doJSON(t, client, http.MethodPost, dts.URL+"/api/bookings", map[string]any{
		"customerName":  "Aarav",
		"customerPhone": "+91 98765 43210",
		"packageId":     "papikondalu-day",
		"travelDate":    "2026-12-25",
		"guests":        2,
	}, dts.URL)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for POST /api/bookings when DB unavailable, got %d", resp.StatusCode)
	}
}

type mockEmailSender struct {
	mu       sync.Mutex
	messages []email.Message
}

func (m *mockEmailSender) Send(_ context.Context, msg email.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = append(m.messages, msg)
	return nil
}

func (m *mockEmailSender) Messages() []email.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]email.Message, len(m.messages))
	copy(out, m.messages)
	return out
}

type mockWhatsAppSender struct {
	mu       sync.Mutex
	messages []whatsapp.Message
}

func (m *mockWhatsAppSender) Send(_ context.Context, msg whatsapp.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = append(m.messages, msg)
	return nil
}

func (m *mockWhatsAppSender) Messages() []whatsapp.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]whatsapp.Message, len(m.messages))
	copy(out, m.messages)
	return out
}

func TestServerNotificationsDispatcherEmailAndWhatsApp(t *testing.T) {
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	st, err := sqlite.New(sqlite.WithDBPath(filepath.Join(dir, "notify.db")), sqlite.WithSeedConfigPath(filepath.Join(staticRoot, "site-config.json")))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	authSvc := auth.NewService(st)
	if _, _, err := authSvc.EnsureAdminUser("admin", "AdminSecret123!", false); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}

	emailRec := &mockEmailSender{}
	emailCh := email.NewNotifierWithSender(email.Config{
		Enabled:        true,
		Provider:       email.ProviderBrevo,
		APIKey:         "xkeysib-never-expose-this",
		From:           "village@gmail.com",
		To:             "owner@gmail.com",
		NotifyCustomer: true,
		Timeout:        5 * time.Second,
	}, emailRec)

	waRec := &mockWhatsAppSender{}
	waCh := whatsapp.NewNotifierWithSender(whatsapp.Config{
		Enabled:           true,
		Provider:          whatsapp.ProviderMeta,
		MetaAccessToken:   "EAAG-never-expose-this",
		MetaPhoneNumberID: "100200300",
		To:                "+91 98765 43210",
		NotifyCustomer:    true,
		Timeout:           5 * time.Second,
	}, waRec)

	dispatcher := notifications.NewDispatcher(emailCh, waCh)
	srv, err := New(Config{
		Store:         st,
		RootDir:       staticRoot,
		UploadsDir:    filepath.Join(dir, "uploads"),
		Notifications: dispatcher,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// Unauthenticated notification endpoints are rejected
	resp, _ := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/notifications", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated GET /api/admin/notifications, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/notifications/email/test", map[string]string{}, ts.URL)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated test notification, got %d", resp.StatusCode)
	}

	// Login as admin
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}

	// GET /api/admin/notifications exposes both channels without leaking secrets
	resp, body := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/notifications", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get notifications failed: %d %s", resp.StatusCode, string(body))
	}
	if strings.Contains(string(body), "xkeysib-never-expose-this") || strings.Contains(string(body), "EAAG-never-expose-this") {
		t.Fatalf("notifications endpoint leaked credentials")
	}
	var notifyResp struct {
		Channels []notifications.ChannelStatus `json:"channels"`
	}
	if err := json.Unmarshal(body, &notifyResp); err != nil {
		t.Fatalf("decode notifications: %v", err)
	}
	if len(notifyResp.Channels) != 2 || notifyResp.Channels[0].ID != "email" || notifyResp.Channels[1].ID != "whatsapp" {
		t.Fatalf("unexpected channels list: %+v", notifyResp.Channels)
	}
	if !notifyResp.Channels[0].Configured || !notifyResp.Channels[1].Configured {
		t.Fatalf("expected both channels configured: %+v", notifyResp.Channels)
	}

	// 1. Public booking creation triggers owner + customer on BOTH Email and WhatsApp
	resp, body = doJSON(t, client, http.MethodPost, ts.URL+"/api/bookings", map[string]any{
		"customerName":  "Meera Devi",
		"customerPhone": "+91 98765 00001",
		"customerEmail": "meera@example.com",
		"packageId":     "papikondalu-day",
		"travelDate":    "2026-12-20",
		"guests":        3,
		"notes":         "Early morning pickup",
	}, ts.URL)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create booking failed: %d %s", resp.StatusCode, string(body))
	}

	// Fetch booking ID from admin list
	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?range=all", nil, "")
	var listResp struct {
		Bookings []model.AdminBookingView `json:"bookings"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &listResp) != nil || len(listResp.Bookings) == 0 {
		t.Fatalf("list bookings failed: %d %s", resp.StatusCode, string(body))
	}
	bookingID := listResp.Bookings[0].ID

	// 2. Same-status PATCH triggers NO notification on either channel
	resp, _ = doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, bookingID), map[string]any{
		"status": "pending",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("same-status patch failed: %d", resp.StatusCode)
	}

	// 3. Status transition pending -> confirmed triggers owner + customer on BOTH channels
	resp, _ = doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, bookingID), map[string]any{
		"status": "confirmed",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm patch failed: %d", resp.StatusCode)
	}

	// 4. Deleting active confirmed booking triggers owner + customer on BOTH channels
	resp, _ = doJSON(t, client, http.MethodDelete, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, bookingID), nil, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete booking failed: %d", resp.StatusCode)
	}

	// 5. Unknown channel returns 404
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/notifications/slack/test", map[string]string{}, ts.URL)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown channel, got %d", resp.StatusCode)
	}

	// 6. Email test: invalid -> 400, valid -> 200
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/notifications/email/test", map[string]string{"to": "not-an-email"}, ts.URL)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid email test recipient, got %d", resp.StatusCode)
	}
	resp, body = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/notifications/email/test", map[string]string{"to": "check@gmail.com"}, ts.URL)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "check@gmail.com") {
		t.Fatalf("test email failed: %d %s", resp.StatusCode, string(body))
	}

	// 7. WhatsApp test: invalid -> 400, valid -> 200
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/notifications/whatsapp/test", map[string]string{"to": "abc"}, ts.URL)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid WhatsApp test recipient, got %d", resp.StatusCode)
	}
	resp, body = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/notifications/whatsapp/test", map[string]string{"to": "+91 90000 12345"}, ts.URL)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "+919000012345") {
		t.Fatalf("test WhatsApp failed: %d %s", resp.StatusCode, string(body))
	}

	// Drain all async workers via common Dispatcher.Close
	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := dispatcher.Close(closeCtx); err != nil {
		t.Fatalf("dispatcher close: %v", err)
	}

	// Expected per channel: created (2) + confirmed (2) + deleted (2) + test (1) = 7
	if len(emailRec.Messages()) != 7 {
		t.Fatalf("expected 7 emails total, got %d", len(emailRec.Messages()))
	}
	if len(waRec.Messages()) != 7 {
		t.Fatalf("expected 7 WhatsApp messages total, got %d", len(waRec.Messages()))
	}

	// Independent channel toggle test: Email disabled, WhatsApp enabled
	emailDisabledRec := &mockEmailSender{}
	waOnlyRec := &mockWhatsAppSender{}
	waOnlyDispatcher := notifications.NewDispatcher(
		email.NewNotifierWithSender(email.Config{Enabled: false, Provider: email.ProviderBrevo}, emailDisabledRec),
		whatsapp.NewNotifierWithSender(whatsapp.Config{
			Enabled:          true,
			Provider:         whatsapp.ProviderTwilio,
			TwilioAccountSID: "AC123",
			TwilioAuthToken:  "tok",
			TwilioFrom:       "+14155238886",
			To:               "+91 98765 43210",
			NotifyCustomer:   false,
		}, waOnlyRec),
	)
	srv2, err := New(Config{
		Store:         st,
		RootDir:       staticRoot,
		UploadsDir:    filepath.Join(dir, "uploads2"),
		Notifications: waOnlyDispatcher,
	})
	if err != nil {
		t.Fatalf("new waOnly server: %v", err)
	}
	ts2 := httptest.NewServer(srv2)
	t.Cleanup(ts2.Close)

	jar2, _ := cookiejar.New(nil)
	client2 := &http.Client{Jar: jar2}
	resp, _ = doJSON(t, client2, http.MethodPost, ts2.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts2.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login waOnly server failed: %d", resp.StatusCode)
	}

	// Booking triggers ONLY WhatsApp (owner-only = 1), 0 emails
	resp, _ = doJSON(t, client2, http.MethodPost, ts2.URL+"/api/bookings", map[string]any{
		"customerName":  "Kiran",
		"customerPhone": "+91 98765 00002",
		"customerEmail": "kiran@example.com",
		"packageId":     "papikondalu-day",
		"travelDate":    "2026-12-21",
		"guests":        2,
	}, ts2.URL)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create booking on waOnly server failed: %d", resp.StatusCode)
	}
	// Email test returns 400 while WhatsApp test returns 200
	resp, _ = doJSON(t, client2, http.MethodPost, ts2.URL+"/api/admin/notifications/email/test", map[string]string{}, ts2.URL)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for disabled email channel test, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, client2, http.MethodPost, ts2.URL+"/api/admin/notifications/whatsapp/test", map[string]string{}, ts2.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for enabled whatsapp channel test, got %d", resp.StatusCode)
	}
	_ = waOnlyDispatcher.Close(closeCtx)
	if len(emailDisabledRec.Messages()) != 0 {
		t.Fatalf("expected 0 emails when email disabled, got %d", len(emailDisabledRec.Messages()))
	}
	if len(waOnlyRec.Messages()) != 2 {
		t.Fatalf("expected 2 WhatsApp messages (1 booking + 1 test), got %d", len(waOnlyRec.Messages()))
	}
}

func TestServerEventPlanningProfilePanelSectionsCapacityAndLogoUpload(t *testing.T) {
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	profilePath := filepath.Join(staticRoot, "profiles", "event-planning.json")
	st, err := sqlite.New(sqlite.WithDBPath(filepath.Join(dir, "events.db")), sqlite.WithSeedConfigPath(profilePath))
	if err != nil {
		t.Fatalf("open event profile store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	authSvc := auth.NewService(st)
	if _, _, err := authSvc.EnsureAdminUser("admin", "AdminSecret123!", false); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}

	srv, err := New(Config{
		Store:      st,
		Auth:       authSvc,
		RootDir:    staticRoot,
		UploadsDir: filepath.Join(dir, "uploads"),
	})
	if err != nil {
		t.Fatalf("new event server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 1. Public /api/site returns Event Planning theme, features, 6 sections (incl. FAQ config + events panels)
	resp, body := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/site failed: %d %s", resp.StatusCode, string(body))
	}
	var site model.SiteConfig
	if err := json.Unmarshal(body, &site); err != nil {
		t.Fatalf("decode /api/site: %v", err)
	}
	if strings.TrimSpace(site.Business.Name) == "" || site.Business.LogoIcon != "sparkles" {
		t.Fatalf("unexpected business identity: %+v", site.Business)
	}
	if site.Features.ShowPricesInBooking || !site.Features.BookingVenueEnabled || site.Features.BookingMaxGuests != 1500 {
		t.Fatalf("unexpected event features: %+v", site.Features)
	}
	if len(site.Sections) != 6 {
		t.Fatalf("expected 6 sections including FAQ, got %d", len(site.Sections))
	}
	var foundFAQ bool
	for _, sec := range site.Sections {
		if sec.Type == "packages" && sec.Panel != "events/packages" {
			t.Fatalf("expected events/packages panel, got %q", sec.Panel)
		}
		if sec.Type == "booking" && sec.Panel != "events/booking" {
			t.Fatalf("expected events/booking panel, got %q", sec.Panel)
		}
		if sec.Type == "faq" {
			foundFAQ = true
			if sec.Panel != "shared/faq" || sec.Config == nil {
				t.Fatalf("expected shared/faq with config, got %+v", sec)
			}
		}
	}
	if !foundFAQ {
		t.Fatalf("expected faq section in event profile")
	}

	// 2. Large banquet booking (1200 guests) succeeds; 1501 exceeds configured capacity
	resp, body = doJSON(t, client, http.MethodPost, ts.URL+"/api/bookings", map[string]any{
		"customerName":  "Divya & Rohit",
		"customerPhone": "+91 98765 11223",
		"packageId":     "grand-banquet-hall",
		"travelDate":    "2027-11-20",
		"guests":        1200,
		"notes":         "Preferred hall: Grand Manor Hall",
	}, ts.URL)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for 1200-guest banquet booking, got %d: %s", resp.StatusCode, string(body))
	}
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/bookings", map[string]any{
		"customerName":  "Too Large",
		"customerPhone": "+91 98765 11223",
		"packageId":     "grand-banquet-hall",
		"travelDate":    "2027-11-21",
		"guests":        1501,
	}, ts.URL)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when guests exceed bookingMaxGuests=1500, got %d", resp.StatusCode)
	}

	// 3. Admin login + POST /api/admin/logo (valid PNG succeeds, invalid bytes rejected)
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin login failed: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/logo", bytes.NewReader(tinyPNG))
	req.Header.Set("Content-Type", "image/png")
	req.Header.Set("Origin", ts.URL)
	logoResp, err := client.Do(req)
	if err != nil {
		t.Fatalf("upload logo request: %v", err)
	}
	logoBody, _ := io.ReadAll(logoResp.Body)
	logoResp.Body.Close()
	if logoResp.StatusCode != http.StatusCreated || !strings.Contains(string(logoBody), `"logoUrl":"uploads/`) {
		t.Fatalf("expected 201 with logoUrl, got %d: %s", logoResp.StatusCode, string(logoBody))
	}

	badReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/logo", strings.NewReader("not-an-image"))
	badReq.Header.Set("Content-Type", "image/png")
	badReq.Header.Set("Origin", ts.URL)
	badResp, err := client.Do(badReq)
	if err != nil {
		t.Fatalf("bad logo request: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid logo image, got %d", badResp.StatusCode)
	}

	// 4. PUT /api/admin/settings persists custom section panel + FAQ config and reflects on GET /api/site
	site.Sections[4].NavLabel = "Hall FAQs"
	site.Sections[4].Config = map[string]any{
		"heading": "Banquet & Decor Questions",
		"items": []map[string]string{
			{"question": "Is valet parking available?", "answer": "Yes, complimentary valet for up to 300 cars."},
		},
	}
	resp, body = doJSON(t, client, http.MethodPut, ts.URL+"/api/admin/settings", map[string]any{
		"demo":     site.Demo,
		"business": site.Business,
		"labels":   site.Labels,
		"theme":    site.Theme,
		"features": site.Features,
		"sections": site.Sections,
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/admin/settings failed: %d %s", resp.StatusCode, string(body))
	}
	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Is valet parking available?") || !strings.Contains(string(body), "Hall FAQs") {
		t.Fatalf("updated FAQ config did not persist on GET /api/site: %d %s", resp.StatusCode, string(body))
	}
}

func TestServerPhotoCategoryUploadUpdateAndSiteExposure(t *testing.T) {
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	profilePath := filepath.Join(staticRoot, "profiles", "event-planning.json")
	st, err := sqlite.New(sqlite.WithDBPath(filepath.Join(dir, "photos.db")), sqlite.WithSeedConfigPath(profilePath))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	authSvc := auth.NewService(st)
	if _, _, err := authSvc.EnsureAdminUser("admin", "AdminSecret123!", false); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}

	srv, err := New(Config{
		Store:      st,
		Auth:       authSvc,
		RootDir:    staticRoot,
		UploadsDir: filepath.Join(dir, "uploads"),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 1. Seeded photos expose both labeled and unlabeled ("") categories on /api/site
	resp, body := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/site failed: %d", resp.StatusCode)
	}
	var site model.SiteConfig
	if err := json.Unmarshal(body, &site); err != nil {
		t.Fatalf("decode /api/site: %v", err)
	}
	var sawLabeled, sawUnlabeled bool
	for _, ph := range site.Photos {
		if ph.Category == "Banquet Hall" {
			sawLabeled = true
		}
		if ph.Category == "" {
			sawUnlabeled = true
		}
	}
	if !sawLabeled || !sawUnlabeled {
		t.Fatalf("expected both labeled and unlabeled seeded photos, got %+v", site.Photos)
	}

	// 2. Login as admin and upload a labeled photo + an unlabeled photo
	resp, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}

	upload := func(query string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/photos/upload?"+query, bytes.NewReader(tinyPNG))
		req.Header.Set("Content-Type", "image/png")
		req.Header.Set("Origin", ts.URL)
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("upload photo %q: %v", query, err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		return r, b
	}

	upResp, upBody := upload("alt=Mandap+arch&folder=gallery&category=Stage+Decor")
	if upResp.StatusCode != http.StatusCreated {
		t.Fatalf("labeled upload failed: %d %s", upResp.StatusCode, string(upBody))
	}
	var createdLabeled model.Photo
	if err := json.Unmarshal(upBody, &createdLabeled); err != nil {
		t.Fatalf("decode created photo: %v", err)
	}
	if createdLabeled.Category != "Stage Decor" {
		t.Fatalf("expected category 'Stage Decor', got %q", createdLabeled.Category)
	}

	// Over-length category on upload returns 400
	badCatResp, _ := upload("alt=Too+long&folder=gallery&category=" + strings.Repeat("a", 41))
	if badCatResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for >40 char upload category, got %d", badCatResp.StatusCode)
	}

	// Unlabeled upload defaults to ""
	unlabeledResp, unlabeledBody := upload("alt=Garden+path&folder=gallery")
	if unlabeledResp.StatusCode != http.StatusCreated {
		t.Fatalf("unlabeled upload failed: %d %s", unlabeledResp.StatusCode, string(unlabeledBody))
	}
	var createdUnlabeled model.Photo
	if err := json.Unmarshal(unlabeledBody, &createdUnlabeled); err != nil {
		t.Fatalf("decode unlabeled photo: %v", err)
	}
	if createdUnlabeled.Category != "" {
		t.Fatalf("expected empty category for unlabeled upload, got %q", createdUnlabeled.Category)
	}

	// 3. PATCH updates category, clears back to "", and rejects >40 chars
	resp, body = doJSON(t, client, http.MethodPatch, ts.URL+"/api/admin/photos/"+createdLabeled.ID, map[string]any{
		"category": "Floral Stage",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"category":"Floral Stage"`) {
		t.Fatalf("PATCH category update failed: %d %s", resp.StatusCode, string(body))
	}

	resp, _ = doJSON(t, client, http.MethodPatch, ts.URL+"/api/admin/photos/"+createdLabeled.ID, map[string]any{
		"category": strings.Repeat("z", 41),
	}, ts.URL)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for >40 char PATCH category, got %d", resp.StatusCode)
	}

	resp, body = doJSON(t, client, http.MethodPatch, ts.URL+"/api/admin/photos/"+createdLabeled.ID, map[string]any{
		"category": "",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH clear category failed: %d %s", resp.StatusCode, string(body))
	}
	var cleared model.Photo
	if err := json.Unmarshal(body, &cleared); err != nil || cleared.Category != "" {
		t.Fatalf("expected cleared category '', got %+v (err=%v)", cleared, err)
	}

	// Update unlabeled photo to a real label and verify on /api/site
	resp, _ = doJSON(t, client, http.MethodPatch, ts.URL+"/api/admin/photos/"+createdUnlabeled.ID, map[string]any{
		"category": "Outdoor Lawn",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH unlabeled->labeled failed: %d", resp.StatusCode)
	}
	resp, body = doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"category":"Outdoor Lawn"`) {
		t.Fatalf("expected updated category on /api/site, got %d %s", resp.StatusCode, string(body))
	}
}

func TestPackageItineraryAPIRoundTrip(t *testing.T) {
	ts, client := newTestServer(t)

	// Login as admin
	resp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}

	// Create a multi-day package with reporting point, important notes, exclusions, and day-by-day itinerary
	createResp, createBody := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/packages", map[string]any{
		"name":           "3-Day Valley Explorer",
		"packageType":    "accommodation",
		"persons":        2,
		"duration":       "3 days · 2 nights",
		"timing":         "Day 1 7:30 AM – Day 3 8:30 PM",
		"summary":        "Hills, river cruise, and waterfalls.",
		"reportingPoint": "Report at Rajahmundry office by 7:15 AM.",
		"importantNotes": "Carry photo ID and warm jacket.",
		"imageId":        "lake",
		"pricing":        []map[string]string{{"label": "Adult", "price": "₹6,500"}},
		"highlights":     []string{"Godavari boat cruise", "2 nights stay"},
		"exclusions":     []string{"Entry tickets", "Personal snacks"},
		"itinerary": []map[string]any{
			{
				"title":      "River Cruise",
				"facilities": "Breakfast, lunch & dinner",
				"stops": []map[string]string{
					{"time": "7:30 AM", "detail": "Road transfer to boat point."},
					{"time": "1:00 PM", "detail": "Perantapalli village visit & lunch."},
				},
			},
			{
				"title":      "Waterfalls & Hills",
				"facilities": "Breakfast, lunch & cottage stay",
				"stops": []map[string]string{
					{"time": "8:30 AM", "detail": "Maredumilli waterfalls & ghat drive."},
				},
			},
		},
		"active": true,
	}, ts.URL)
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating itinerary package, got %d: %s", createResp.StatusCode, string(createBody))
	}
	var created model.Package
	if err := json.Unmarshal(createBody, &created); err != nil {
		t.Fatalf("decode created package: %v", err)
	}
	if len(created.Itinerary) != 2 || len(created.Exclusions) != 2 || created.ReportingPoint == "" {
		t.Fatalf("created package missing itinerary/exclusions/reportingPoint: %+v", created)
	}

	// Verify /api/site exposes full itinerary details
	siteResp, siteBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	var pubSite model.SiteConfig
	if siteResp.StatusCode != http.StatusOK || json.Unmarshal(siteBody, &pubSite) != nil {
		t.Fatalf("GET /api/site failed: %d %s", siteResp.StatusCode, string(siteBody))
	}
	var found *model.Package
	for i := range pubSite.Packages {
		if pubSite.Packages[i].ID == created.ID {
			found = &pubSite.Packages[i]
			break
		}
	}
	if found == nil ||
		found.ReportingPoint != "Report at Rajahmundry office by 7:15 AM." ||
		len(found.Exclusions) != 2 ||
		len(found.Itinerary) != 2 ||
		found.Itinerary[0].Stops[1].Detail != "Perantapalli village visit & lunch." {
		t.Fatalf("expected full itinerary on /api/site, got: %+v", found)
	}

	// Update via PUT preserves and updates itinerary
	created.Itinerary[0].Title = "Godavari River Cruise"
	updResp, updBody := doJSON(t, client, http.MethodPut, ts.URL+"/api/admin/packages/"+created.ID, created, ts.URL)
	if updResp.StatusCode != http.StatusOK || !strings.Contains(string(updBody), "Godavari River Cruise") {
		t.Fatalf("expected 200 updating itinerary package, got %d: %s", updResp.StatusCode, string(updBody))
	}

	// Reject invalid itinerary day without title
	badResp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/packages", map[string]any{
		"name":     "Broken Itinerary",
		"duration": "2 days",
		"imageId":  "lake",
		"itinerary": []map[string]any{
			{"title": "", "stops": []map[string]string{{"detail": "Depart"}}},
		},
	}, ts.URL)
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for blank itinerary day title, got %d", badResp.StatusCode)
	}
}

func TestBrandedHTMLTitleInjectionAndBookingsPaginationAPI(t *testing.T) {
	ts, client := newTestServer(t)

	// Login as admin
	resp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}

	// 1. Update business name/region/description (including characters needing HTML escaping)
	getResp, getBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/settings", nil, "")
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/admin/settings failed: %d", getResp.StatusCode)
	}
	var current map[string]any
	if err := json.Unmarshal(getBody, &current); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}
	biz := current["business"].(map[string]any)
	biz["name"] = "Jabili Boat & Cruise"
	biz["region"] = "Papikondalu <Godavari>"
	biz["description"] = `Village cruises & "sunset" rides.`
	putResp, putBody := doJSON(t, client, http.MethodPut, ts.URL+"/api/admin/settings", current, ts.URL)
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/admin/settings failed: %d %s", putResp.StatusCode, string(putBody))
	}

	// Verify SSR <title> and <meta name="description"> on /, /index.html, and /admin
	for _, path := range []string{"/", "/index.html"} {
		htmlResp, err := client.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		raw, _ := io.ReadAll(htmlResp.Body)
		htmlResp.Body.Close()
		doc := string(raw)
		wantTitle := "<title>Jabili Boat &amp; Cruise | Papikondalu &lt;Godavari&gt;</title>"
		wantDesc := `<meta name="description" content="Village cruises &amp; &#34;sunset&#34; rides.">`
		if htmlResp.StatusCode != http.StatusOK || !strings.Contains(doc, wantTitle) || !strings.Contains(doc, wantDesc) || strings.Contains(doc, "River &amp; Reed") {
			t.Fatalf("GET %s missing SSR brand title/description: status=%d", path, htmlResp.StatusCode)
		}
	}

	adminHTMLResp, err := client.Get(ts.URL + "/admin")
	if err != nil {
		t.Fatalf("GET /admin: %v", err)
	}
	adminRaw, _ := io.ReadAll(adminHTMLResp.Body)
	adminHTMLResp.Body.Close()
	if adminHTMLResp.StatusCode != http.StatusOK || !strings.Contains(string(adminRaw), "<title>Admin Dashboard | Jabili Boat &amp; Cruise</title>") {
		t.Fatalf("GET /admin missing SSR brand title: status=%d", adminHTMLResp.StatusCode)
	}

	// 2. Create 3 bookings across different trip dates and test pagination + dual date filters + masked search
	today := time.Now().UTC().Format("2006-01-02")
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	nextMonth := time.Now().UTC().AddDate(0, 0, 40).Format("2006-01-02")

	for _, b := range []map[string]any{
		{"customerName": "Guest One", "customerPhone": "+91 98111 00001", "packageId": "help", "travelDate": today, "guests": 2},
		{"customerName": "Guest Two", "customerPhone": "+91 98222 00002", "packageId": "help", "travelDate": tomorrow, "guests": 4},
		{"customerName": "Guest Three", "customerPhone": "+91 98333 00003", "packageId": "help", "travelDate": nextMonth, "guests": 3},
	} {
		cResp, cBody := doJSON(t, client, http.MethodPost, ts.URL+"/api/bookings", b, ts.URL)
		if cResp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /api/bookings failed: %d %s", cResp.StatusCode, string(cBody))
		}
	}

	type pagedBookings struct {
		Range      string                   `json:"range"`
		TripRange  string                   `json:"tripRange"`
		Bookings   []model.AdminBookingView `json:"bookings"`
		Pagination struct {
			Page       int `json:"page"`
			PageSize   int `json:"pageSize"`
			Total      int `json:"total"`
			TotalPages int `json:"totalPages"`
		} `json:"pagination"`
	}

	// Page 1 of 2 (pageSize=2)
	p1Resp, p1Body := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?range=all&page=1&pageSize=2", nil, "")
	var p1 pagedBookings
	if p1Resp.StatusCode != http.StatusOK || json.Unmarshal(p1Body, &p1) != nil {
		t.Fatalf("GET paged bookings failed: %d %s", p1Resp.StatusCode, string(p1Body))
	}
	if len(p1.Bookings) != 2 || p1.Pagination.Total != 3 || p1.Pagination.TotalPages != 2 || p1.Pagination.Page != 1 {
		t.Fatalf("unexpected page 1 payload: %+v", p1)
	}

	// Trip date filter: tomorrow
	tResp, tBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?tripRange=tomorrow&tripFrom="+tomorrow, nil, "")
	var tRes pagedBookings
	if tResp.StatusCode != http.StatusOK || json.Unmarshal(tBody, &tRes) != nil {
		t.Fatalf("GET tripRange=tomorrow failed: %d %s", tResp.StatusCode, string(tBody))
	}
	if tRes.TripRange != "tomorrow" || tRes.Range != "all" || tRes.Pagination.Total != 1 || tRes.Bookings[0].TravelDate != tomorrow {
		t.Fatalf("unexpected tripRange=tomorrow payload: %+v", tRes)
	}

	// Relative minute filter: last 10 min returns all 3 freshly created bookings
	relResp, relBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?range=relative&lastValue=10&lastUnit=min", nil, "")
	var relRes pagedBookings
	if relResp.StatusCode != http.StatusOK || json.Unmarshal(relBody, &relRes) != nil || relRes.Pagination.Total != 3 {
		t.Fatalf("expected 3 bookings in last 10 min, got status=%d body=%s", relResp.StatusCode, string(relBody))
	}

	// Masked search blocks phone matching; reveal=1 allows phone matching
	mResp, mBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?range=all&q=98222&reveal=0", nil, "")
	var mRes pagedBookings
	if mResp.StatusCode != http.StatusOK || json.Unmarshal(mBody, &mRes) != nil || mRes.Pagination.Total != 0 {
		t.Fatalf("expected masked search to return 0 for phone query, got %+v", mRes)
	}
	uResp, uBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?range=all&q=98222&reveal=1", nil, "")
	var uRes pagedBookings
	if uResp.StatusCode != http.StatusOK || json.Unmarshal(uBody, &uRes) != nil || uRes.Pagination.Total != 1 || uRes.Bookings[0].TravelDate != tomorrow {
		t.Fatalf("expected unmasked search to match Guest Two, got %+v", uRes)
	}

	// 3. PATCH /api/admin/bookings/{id} supports note-only and status+note updates with admin username attribution
	targetID := uRes.Bookings[0].ID
	nResp, nBody := doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, targetID), map[string]any{
		"status": "pending",
		"note":   "Spoke with guest; confirmed boarding at 7:00 AM.",
		"reveal": true,
	}, ts.URL)
	var detail model.AdminBookingView
	if nResp.StatusCode != http.StatusOK || json.Unmarshal(nBody, &detail) != nil {
		t.Fatalf("PATCH note-only failed: %d %s", nResp.StatusCode, string(nBody))
	}
	if detail.Status != "pending" || detail.AdminNoteCount != 1 || len(detail.Activities) != 1 || detail.Activities[0].Author != "admin" {
		t.Fatalf("unexpected note-only response: %+v", detail)
	}

	sResp, sBody := doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, targetID), map[string]any{
		"status": "confirmed",
		"note":   "Advance received via UPI",
		"reveal": false,
	}, ts.URL)
	if sResp.StatusCode != http.StatusOK || json.Unmarshal(sBody, &detail) != nil {
		t.Fatalf("PATCH status+note failed: %d %s", sResp.StatusCode, string(sBody))
	}
	if detail.Status != "confirmed" || detail.AdminNoteCount != 2 || len(detail.Activities) != 2 || detail.Activities[0].PreviousStatus != "pending" || detail.Activities[0].NewStatus != "confirmed" {
		t.Fatalf("unexpected status+note response: %+v", detail)
	}

	// GET list reflects AdminNoteCount & LatestAdminNote for the table badge
	lResp, lBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?range=all&q=98222&reveal=1", nil, "")
	var lRes pagedBookings
	if lResp.StatusCode != http.StatusOK || json.Unmarshal(lBody, &lRes) != nil || len(lRes.Bookings) != 1 {
		t.Fatalf("GET list after note failed: %d %s", lResp.StatusCode, string(lBody))
	}
	if lRes.Bookings[0].AdminNoteCount != 2 || lRes.Bookings[0].LatestAdminNote != "Advance received via UPI" {
		t.Fatalf("expected note summary on list endpoint, got %+v", lRes.Bookings[0])
	}
}

func TestServerSoftDeleteBookingAndPackagePreservesDBRows(t *testing.T) {
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	dbPath := filepath.Join(dir, "softdelete.db")
	st, err := sqlite.New(sqlite.WithDBPath(dbPath), sqlite.WithSeedConfigPath(filepath.Join(staticRoot, "site-config.json")))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	authSvc := auth.NewService(st)
	if _, _, err := authSvc.EnsureAdminUser("owner", "OwnerSecret123!", false); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}

	wrapped := cache.WrapStore(st, cache.Config{Enabled: true, TTL: 10 * time.Minute})
	srv, err := New(Config{
		Store:      wrapped,
		Auth:       authSvc,
		RootDir:    staticRoot,
		UploadsDir: filepath.Join(dir, "uploads"),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// Login as "owner"
	resp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "owner", "password": "OwnerSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}

	// Create a package via admin API, book it, and add an internal note
	pkgResp, pkgBody := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/packages", map[string]any{
		"name":        "Soft Delete River Special",
		"packageType": "sightseeing",
		"persons":     2,
		"duration":    "1 Day",
		"imageUrl":    "https://images.example.com/river-special.jpg",
		"pricing":     []map[string]string{{"label": "Adult", "price": "₹1,500"}},
		"highlights":  []string{"Guided morning ride"},
		"active":      true,
	}, ts.URL)
	if pkgResp.StatusCode != http.StatusCreated {
		t.Fatalf("create package failed: %d %s", pkgResp.StatusCode, string(pkgBody))
	}
	var createdPkg model.Package
	if err := json.Unmarshal(pkgBody, &createdPkg); err != nil {
		t.Fatalf("decode package: %v", err)
	}

	bResp, bBody := doJSON(t, client, http.MethodPost, ts.URL+"/api/bookings", map[string]any{
		"customerName":  "Lakshmi Narayana",
		"customerPhone": "+91 98111 22222",
		"packageId":     createdPkg.ID,
		"travelDate":    "2026-12-31",
		"guests":        3,
		"notes":         "Window seat preference",
	}, ts.URL)
	if bResp.StatusCode != http.StatusCreated {
		t.Fatalf("create booking failed: %d %s", bResp.StatusCode, string(bBody))
	}

	listResp, listBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/bookings?range=all", nil, "")
	var bList struct {
		Bookings []model.AdminBookingView `json:"bookings"`
	}
	if listResp.StatusCode != http.StatusOK || json.Unmarshal(listBody, &bList) != nil || len(bList.Bookings) != 1 {
		t.Fatalf("list bookings failed: %d %s", listResp.StatusCode, string(listBody))
	}
	bookingID := bList.Bookings[0].ID

	// Add an internal note before soft-deleting
	noteResp, _ := doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, bookingID), map[string]any{
		"status": "confirmed",
		"note":   "Confirmed over phone",
	}, ts.URL)
	if noteResp.StatusCode != http.StatusOK {
		t.Fatalf("patch booking note failed: %d", noteResp.StatusCode)
	}

	// Soft-delete booking via HTTP DELETE
	delBResp, _ := doJSON(t, client, http.MethodDelete, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, bookingID), nil, ts.URL)
	if delBResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE booking failed: %d", delBResp.StatusCode)
	}
	// Repeat DELETE, GET, PATCH return 404
	if r, _ := doJSON(t, client, http.MethodDelete, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, bookingID), nil, ts.URL); r.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on repeat DELETE booking, got %d", r.StatusCode)
	}
	if r, _ := doJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, bookingID), nil, ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on GET soft-deleted booking, got %d", r.StatusCode)
	}
	if r, _ := doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/admin/bookings/%d", ts.URL, bookingID), map[string]any{"status": "cancelled"}, ts.URL); r.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on PATCH soft-deleted booking, got %d", r.StatusCode)
	}

	// Soft-delete package via HTTP DELETE
	delPResp, _ := doJSON(t, client, http.MethodDelete, ts.URL+"/api/admin/packages/"+createdPkg.ID, nil, ts.URL)
	if delPResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE package failed: %d", delPResp.StatusCode)
	}
	// Repeat DELETE and PUT return 404; public /api/site omits soft-deleted package
	if r, _ := doJSON(t, client, http.MethodDelete, ts.URL+"/api/admin/packages/"+createdPkg.ID, nil, ts.URL); r.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on repeat DELETE package, got %d", r.StatusCode)
	}
	if r, _ := doJSON(t, client, http.MethodPut, ts.URL+"/api/admin/packages/"+createdPkg.ID, map[string]any{
		"name":     "Should Fail",
		"duration": "1 Day",
		"imageUrl": "https://images.example.com/x.jpg",
	}, ts.URL); r.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on PUT soft-deleted package, got %d", r.StatusCode)
	}
	siteResp, siteBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/site", nil, "")
	if siteResp.StatusCode != http.StatusOK || strings.Contains(string(siteBody), "Soft Delete River Special") {
		t.Fatalf("soft-deleted package leaked into /api/site: %d", siteResp.StatusCode)
	}
	// Admin bookings list and dashboard stats show 0 active bookings
	dashResp, dashBody := doJSON(t, client, http.MethodGet, ts.URL+"/api/admin/dashboard", nil, "")
	if dashResp.StatusCode != http.StatusOK || !strings.Contains(string(dashBody), `"totalBookings":0`) {
		t.Fatalf("expected totalBookings=0 after soft delete, got %d %s", dashResp.StatusCode, string(dashBody))
	}

	// Directly inspect SQLite to prove BOTH rows and booking_activities remain intact
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	defer rawDB.Close()

	var bName, bDelAt, bDelBy string
	if err := rawDB.QueryRow(`SELECT customer_name, deleted_at, deleted_by FROM bookings WHERE id = ?`, bookingID).Scan(&bName, &bDelAt, &bDelBy); err != nil {
		t.Fatalf("booking row missing from SQLite: %v", err)
	}
	if bName != "Lakshmi Narayana" || bDelAt == "" || bDelBy != "owner" {
		t.Fatalf("unexpected booking row in SQLite: name=%q deleted_at=%q deleted_by=%q", bName, bDelAt, bDelBy)
	}
	var actCount int
	if err := rawDB.QueryRow(`SELECT COUNT(*) FROM booking_activities WHERE booking_id = ?`, bookingID).Scan(&actCount); err != nil || actCount != 1 {
		t.Fatalf("expected 1 preserved booking_activity in SQLite, got %d err=%v", actCount, err)
	}

	var pName, pDelAt, pDelBy string
	var pActive int
	if err := rawDB.QueryRow(`SELECT name, active, deleted_at, deleted_by FROM packages WHERE id = ?`, createdPkg.ID).Scan(&pName, &pActive, &pDelAt, &pDelBy); err != nil {
		t.Fatalf("package row missing from SQLite: %v", err)
	}
	if pName != "Soft Delete River Special" || pActive != 0 || pDelAt == "" || pDelBy != "owner" {
		t.Fatalf("unexpected package row in SQLite: name=%q active=%d deleted_at=%q deleted_by=%q", pName, pActive, pDelAt, pDelBy)
	}
}

func TestUploadLocalCacheAndDBFallbackHydration(t *testing.T) {
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	uploadsDir := filepath.Join(dir, "uploads")
	st, err := sqlite.New(
		sqlite.WithDBPath(filepath.Join(dir, "media.db")),
		sqlite.WithSeedConfigPath(filepath.Join(staticRoot, "site-config.json")),
	)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	authSvc := auth.NewService(st)
	if _, _, err := authSvc.EnsureAdminUser("admin", "AdminSecret123!", false); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	srv, err := New(Config{
		Store:      st,
		Auth:       authSvc,
		RootDir:    staticRoot,
		UploadsDir: uploadsDir,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}

	// 1. Upload photo -> saved on both local disk and DB
	upReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/photos/upload?alt=Cold+Cache+Test&folder=gallery&enabled=true", bytes.NewReader(tinyPNG))
	upReq.Header.Set("Origin", ts.URL)
	upReq.Header.Set("Content-Type", "image/png")
	upResp, err := client.Do(upReq)
	if err != nil {
		t.Fatalf("upload photo: %v", err)
	}
	upBody, _ := io.ReadAll(upResp.Body)
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for photo upload, got %d: %s", upResp.StatusCode, string(upBody))
	}
	var photo model.Photo
	if err := json.Unmarshal(upBody, &photo); err != nil {
		t.Fatalf("decode uploaded photo: %v", err)
	}
	filename := strings.TrimPrefix(photo.Src, "uploads/")
	localPath := filepath.Join(uploadsDir, filename)
	if _, err := os.Stat(localPath); err != nil {
		t.Fatalf("expected uploaded photo cached locally at %s: %v", localPath, err)
	}
	if _, err := st.GetMediaAsset(filename); err != nil {
		t.Fatalf("expected uploaded photo persisted in DB: %v", err)
	}

	// 2. Simulate ephemeral disk wipe (e.g., Render redeploy) by deleting local file
	if err := os.Remove(localPath); err != nil {
		t.Fatalf("remove local upload: %v", err)
	}

	// 3. Concurrent requests on cold cache fetch from DB, serve exact bytes, and re-hydrate local disk
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := http.Get(ts.URL + "/" + photo.Src)
			if err != nil {
				errs <- err
				return
			}
			defer r.Body.Close()
			got, _ := io.ReadAll(r.Body)
			if r.StatusCode != http.StatusOK {
				errs <- fmt.Errorf("expected 200 on DB fallback serve, got %d", r.StatusCode)
				return
			}
			if !bytes.Equal(got, tinyPNG) {
				errs <- fmt.Errorf("served bytes mismatch: got %d bytes want %d", len(got), len(tinyPNG))
				return
			}
			if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/png") {
				errs <- fmt.Errorf("unexpected Content-Type %q", ct)
				return
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	rehydrated, err := os.ReadFile(localPath)
	if err != nil || !bytes.Equal(rehydrated, tinyPNG) {
		t.Fatalf("expected local file re-hydrated on disk after DB fallback, err=%v", err)
	}

	// 4. Logo upload also survives local disk wipe via DB fallback
	logoReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/logo", bytes.NewReader(tinyPNG))
	logoReq.Header.Set("Origin", ts.URL)
	logoReq.Header.Set("Content-Type", "image/png")
	logoResp, err := client.Do(logoReq)
	if err != nil {
		t.Fatalf("logo upload: %v", err)
	}
	var logoOut struct {
		LogoURL string `json:"logoUrl"`
	}
	_ = json.NewDecoder(logoResp.Body).Decode(&logoOut)
	logoResp.Body.Close()
	logoLocal := filepath.Join(uploadsDir, strings.TrimPrefix(logoOut.LogoURL, "uploads/"))
	_ = os.Remove(logoLocal)
	logoFetch, err := http.Get(ts.URL + "/" + logoOut.LogoURL)
	if err != nil {
		t.Fatalf("fetch wiped logo: %v", err)
	}
	logoBytes, _ := io.ReadAll(logoFetch.Body)
	logoFetch.Body.Close()
	if logoFetch.StatusCode != http.StatusOK || !bytes.Equal(logoBytes, tinyPNG) {
		t.Fatalf("expected 200 and matching bytes for DB-hydrated logo, got %d", logoFetch.StatusCode)
	}
	if _, err := os.Stat(logoLocal); err != nil {
		t.Fatalf("expected logo re-hydrated to local disk: %v", err)
	}

	// 5. Deleting photo via API removes BOTH local disk file and DB media blob
	delResp, delBody := doJSON(t, client, http.MethodDelete, ts.URL+"/api/admin/photos/"+photo.ID, nil, ts.URL)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete photo failed: %d %s", delResp.StatusCode, string(delBody))
	}
	if _, err := os.Stat(localPath); !os.IsNotExist(err) {
		t.Fatalf("expected local photo file removed after delete")
	}
	if _, err := st.GetMediaAsset(filename); err == nil {
		t.Fatalf("expected DB media asset removed after photo delete")
	}
	goneResp, _ := http.Get(ts.URL + "/" + photo.Src)
	goneResp.Body.Close()
	if goneResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for deleted photo, got %d", goneResp.StatusCode)
	}

	// 6. Failed AddPhoto metadata rolls back BOTH local file and DB media blob
	beforeFiles, _ := os.ReadDir(uploadsDir)
	badFolderReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/photos/upload?alt=Bad+Folder&folder=invalid", bytes.NewReader(tinyPNG))
	badFolderReq.Header.Set("Origin", ts.URL)
	badFolderReq.Header.Set("Content-Type", "image/png")
	badFolderResp, err := client.Do(badFolderReq)
	if err != nil {
		t.Fatalf("bad folder upload: %v", err)
	}
	badFolderResp.Body.Close()
	if badFolderResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid folder, got %d", badFolderResp.StatusCode)
	}
	afterFiles, _ := os.ReadDir(uploadsDir)
	if len(afterFiles) != len(beforeFiles) {
		t.Fatalf("expected failed upload to roll back local file (before=%d after=%d)", len(beforeFiles), len(afterFiles))
	}

	// 7. Legacy local-only upload file (not in DB) still serves directly from local fast path
	legacyPath := filepath.Join(uploadsDir, "legacy-local.png")
	if err := os.WriteFile(legacyPath, tinyPNG, 0o644); err != nil {
		t.Fatalf("write legacy local upload: %v", err)
	}
	legacyResp, err := http.Get(ts.URL + "/uploads/legacy-local.png")
	if err != nil {
		t.Fatalf("fetch legacy local upload: %v", err)
	}
	legacyBytes, _ := io.ReadAll(legacyResp.Body)
	legacyResp.Body.Close()
	if legacyResp.StatusCode != http.StatusOK || !bytes.Equal(legacyBytes, tinyPNG) {
		t.Fatalf("expected 200 for legacy local-only upload, got %d", legacyResp.StatusCode)
	}
}

func makeTestOpaquePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / w),
				G: uint8((y * 255) / h),
				B: uint8(((x + y) * 127) / (w + h)),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode opaque png: %v", err)
	}
	return buf.Bytes()
}

func makeTestTransparentPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Leave outer corners fully transparent, draw an opaque badge in the center.
	for y := h / 4; y < (3*h)/4; y++ {
		for x := w / 4; x < (3*w)/4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode transparent png: %v", err)
	}
	return buf.Bytes()
}

func makeTestExifRotatedJPEG(t *testing.T, w, h int, orientation uint16) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8((x * 200) / w), G: uint8((y * 200) / h), B: 90, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	jb := raw.Bytes()
	if len(jb) < 2 || jb[0] != 0xFF || jb[1] != 0xD8 {
		t.Fatalf("unexpected jpeg header")
	}
	// Minimal big-endian APP1 EXIF segment carrying tag 0x0112 (Orientation).
	tiff := []byte{
		'E', 'x', 'i', 'f', 0x00, 0x00,
		'M', 'M', 0x00, 0x2A, 0x00, 0x00, 0x00, 0x08,
		0x00, 0x01, // 1 IFD0 entry
		0x01, 0x12, // tag = Orientation
		0x00, 0x03, // type = SHORT
		0x00, 0x00, 0x00, 0x01, // count = 1
		byte(orientation >> 8), byte(orientation), 0x00, 0x00, // value
		0x00, 0x00, 0x00, 0x00, // next IFD offset = 0
	}
	segLen := len(tiff) + 2
	var out bytes.Buffer
	out.Write(jb[:2])
	out.Write([]byte{0xFF, 0xE1, byte(segLen >> 8), byte(segLen)})
	out.Write(tiff)
	out.Write(jb[2:])
	return out.Bytes()
}

func TestUploadPreviewVariantGenerationHydrationAndCleanup(t *testing.T) {
	dir := t.TempDir()
	staticRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs static root: %v", err)
	}
	uploadsDir := filepath.Join(dir, "uploads")
	st, err := sqlite.New(sqlite.WithDBPath(filepath.Join(dir, "preview.db")), sqlite.WithSeedConfigPath(filepath.Join(staticRoot, "site-config.json")))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	authSvc := auth.NewService(st)
	if _, _, err := authSvc.EnsureAdminUser("admin", "AdminSecret123!", false); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	srv, err := New(Config{
		Store:      st,
		Auth:       authSvc,
		RootDir:    staticRoot,
		UploadsDir: uploadsDir,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]string{
		"username": "admin", "password": "AdminSecret123!",
	}, ts.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}

	uploadPhoto := func(alt, contentType string, payload []byte) model.Photo {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/photos/upload?alt="+alt+"&folder=gallery", bytes.NewReader(payload))
		req.Header.Set("Origin", ts.URL)
		req.Header.Set("Content-Type", contentType)
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("upload %s: %v", alt, err)
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("upload %s failed: %d %s", alt, r.StatusCode, string(body))
		}
		var p model.Photo
		if err := json.Unmarshal(body, &p); err != nil {
			t.Fatalf("decode photo %s: %v", alt, err)
		}
		return p
	}

	// 1. Large opaque PNG (1600x1000) -> 600x375 JPEG preview stored locally and in DB
	opaquePNG := makeTestOpaquePNG(t, 1600, 1000)
	opaquePhoto := uploadPhoto("River+Sunset", "image/png", opaquePNG)
	opaqueName := strings.TrimPrefix(opaquePhoto.Src, "uploads/")
	opaquePreviewName, err := model.PreviewMediaFilename(opaqueName)
	if err != nil {
		t.Fatalf("preview filename: %v", err)
	}

	prevResp, err := http.Get(ts.URL + "/" + opaquePhoto.Src + "?variant=preview")
	if err != nil {
		t.Fatalf("fetch opaque preview: %v", err)
	}
	prevBytes, _ := io.ReadAll(prevResp.Body)
	prevResp.Body.Close()
	if prevResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for opaque preview, got %d", prevResp.StatusCode)
	}
	if ct := prevResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/jpeg") {
		t.Fatalf("expected image/jpeg preview for opaque PNG, got %q", ct)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(prevBytes))
	if err != nil || format != "jpeg" || cfg.Width != 600 || cfg.Height != 375 {
		t.Fatalf("expected 600x375 jpeg preview, got %dx%d %q (err=%v)", cfg.Width, cfg.Height, format, err)
	}
	if len(prevBytes) >= len(opaquePNG) {
		t.Fatalf("expected preview (%d bytes) smaller than original (%d bytes)", len(prevBytes), len(opaquePNG))
	}

	// Direct access to preview_* filename is blocked; unknown variant is rejected with 400
	directResp, _ := http.Get(ts.URL + "/uploads/" + opaquePreviewName)
	directResp.Body.Close()
	if directResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for direct /uploads/preview_* request, got %d", directResp.StatusCode)
	}
	badVarResp, _ := http.Get(ts.URL + "/" + opaquePhoto.Src + "?variant=huge")
	badVarResp.Body.Close()
	if badVarResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown variant, got %d", badVarResp.StatusCode)
	}

	// Local preview wipe re-hydrates from DB back to disk
	previewLocalPath := filepath.Join(uploadsDir, opaquePreviewName)
	if err := os.Remove(previewLocalPath); err != nil {
		t.Fatalf("remove local preview: %v", err)
	}
	hydratedResp, err := http.Get(ts.URL + "/" + opaquePhoto.Src + "?variant=preview")
	if err != nil {
		t.Fatalf("fetch hydrated preview: %v", err)
	}
	hydratedBytes, _ := io.ReadAll(hydratedResp.Body)
	hydratedResp.Body.Close()
	if hydratedResp.StatusCode != http.StatusOK || !bytes.Equal(hydratedBytes, prevBytes) {
		t.Fatalf("expected hydrated preview bytes to match (status=%d)", hydratedResp.StatusCode)
	}
	if _, err := os.Stat(previewLocalPath); err != nil {
		t.Fatalf("expected local preview re-hydrated on disk: %v", err)
	}

	// Deleting photo removes BOTH original and preview from disk and DB
	delResp, _ := doJSON(t, client, http.MethodDelete, ts.URL+"/api/admin/photos/"+opaquePhoto.ID, nil, ts.URL)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete opaque photo failed: %d", delResp.StatusCode)
	}
	if _, err := os.Stat(previewLocalPath); !os.IsNotExist(err) {
		t.Fatalf("expected local preview file deleted with photo")
	}
	if _, err := st.GetMediaAsset(opaquePreviewName); err == nil {
		t.Fatalf("expected DB preview asset deleted with photo")
	}
	gonePrev, _ := http.Get(ts.URL + "/" + opaquePhoto.Src + "?variant=preview")
	gonePrev.Body.Close()
	if gonePrev.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for deleted photo preview, got %d", gonePrev.StatusCode)
	}

	// 2. Transparent PNG (1000x800) preserves alpha channel as 600x480 image/png
	transPNG := makeTestTransparentPNG(t, 1000, 800)
	transPhoto := uploadPhoto("Brand+Badge", "image/png", transPNG)
	transResp, err := http.Get(ts.URL + "/" + transPhoto.Src + "?variant=preview")
	if err != nil {
		t.Fatalf("fetch transparent preview: %v", err)
	}
	transBytes, _ := io.ReadAll(transResp.Body)
	transResp.Body.Close()
	if transResp.StatusCode != http.StatusOK || !strings.HasPrefix(transResp.Header.Get("Content-Type"), "image/png") {
		t.Fatalf("expected 200 image/png for transparent preview, got %d %q", transResp.StatusCode, transResp.Header.Get("Content-Type"))
	}
	decodedTrans, _, err := image.Decode(bytes.NewReader(transBytes))
	if err != nil {
		t.Fatalf("decode transparent preview: %v", err)
	}
	if b := decodedTrans.Bounds(); b.Dx() != 600 || b.Dy() != 480 {
		t.Fatalf("expected 600x480 transparent preview, got %dx%d", b.Dx(), b.Dy())
	}
	if _, _, _, a := decodedTrans.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("expected transparent corner pixel alpha=0, got %d", a)
	}

	// 3. EXIF Orientation=6 (raw 1200x800) produces upright portrait 400x600 preview
	exifJPEG := makeTestExifRotatedJPEG(t, 1200, 800, 6)
	exifPhoto := uploadPhoto("Portrait+Boat", "image/jpeg", exifJPEG)
	exifResp, err := http.Get(ts.URL + "/" + exifPhoto.Src + "?variant=preview")
	if err != nil {
		t.Fatalf("fetch exif preview: %v", err)
	}
	exifBytes, _ := io.ReadAll(exifResp.Body)
	exifResp.Body.Close()
	exifCfg, _, err := image.DecodeConfig(bytes.NewReader(exifBytes))
	if err != nil || exifCfg.Width != 400 || exifCfg.Height != 600 {
		t.Fatalf("expected EXIF-rotated upright portrait 400x600 preview, got %dx%d (err=%v)", exifCfg.Width, exifCfg.Height, err)
	}

	// 4. Legacy DB original without a stored preview_* lazily generates, persists, and serves preview
	legacyName := "legacy-db-photo.png"
	if err := st.SaveMediaAsset(model.MediaAsset{
		Filename:    legacyName,
		ContentType: "image/png",
		Data:        opaquePNG,
	}); err != nil {
		t.Fatalf("seed legacy DB media: %v", err)
	}
	legacyPrevResp, err := http.Get(ts.URL + "/uploads/" + legacyName + "?variant=preview")
	if err != nil {
		t.Fatalf("fetch legacy preview: %v", err)
	}
	legacyPrevBytes, _ := io.ReadAll(legacyPrevResp.Body)
	legacyPrevResp.Body.Close()
	if legacyPrevResp.StatusCode != http.StatusOK || !strings.HasPrefix(legacyPrevResp.Header.Get("Content-Type"), "image/jpeg") {
		t.Fatalf("expected lazy 200 image/jpeg preview for legacy upload, got %d %q", legacyPrevResp.StatusCode, legacyPrevResp.Header.Get("Content-Type"))
	}
	legCfg, _, err := image.DecodeConfig(bytes.NewReader(legacyPrevBytes))
	if err != nil || legCfg.Width != 600 || legCfg.Height != 375 {
		t.Fatalf("expected 600x375 lazy preview, got %dx%d (err=%v)", legCfg.Width, legCfg.Height, err)
	}
	legacyPreviewName, err := model.PreviewMediaFilename(legacyName)
	if err != nil {
		t.Fatalf("legacy preview filename: %v", err)
	}
	if _, err := st.GetMediaAsset(legacyPreviewName); err != nil {
		t.Fatalf("expected lazy preview backfilled into DB: %v", err)
	}
}
