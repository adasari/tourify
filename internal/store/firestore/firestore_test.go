package firestore

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"boat-tourism/internal/auth"
	"boat-tourism/internal/model"
	"boat-tourism/internal/secretbox"
	"boat-tourism/internal/store"
)

func generateTestServiceAccountJSON(t *testing.T, tokenURI string) string {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	raw, err := json.Marshal(map[string]string{
		"type":         "service_account",
		"client_email": "tourify-bot@demo-project.iam.gserviceaccount.com",
		"private_key":  string(pemBytes),
		"token_uri":    tokenURI,
	})
	if err != nil {
		t.Fatalf("marshal service account: %v", err)
	}
	return string(raw)
}

func startMockFirestoreAndOAuthServer(t *testing.T, projectID, databaseID, expectedBearer string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	collections := make(map[string]map[string]fsDocument)
	prefix := "/v1/projects/" + projectID + "/databases/" + databaseID + "/documents/"

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Mock OAuth2 JWT token exchange endpoint
		if r.URL.Path == "/oauth2/token" && r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil || r.FormValue("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || strings.Count(r.FormValue("assertion"), ".") != 2 {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": expectedBearer,
				"expires_in":   3600,
				"token_type":   "Bearer",
			})
			return
		}

		if expectedBearer != "" && r.Header.Get("Authorization") != "Bearer "+expectedBearer {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
			return
		}

		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, prefix)
		parts := strings.Split(rest, "/")

		mu.Lock()
		defer mu.Unlock()

		// Collection LIST: GET /documents/{collection}
		if len(parts) == 1 && r.Method == http.MethodGet {
			col := parts[0]
			docs := make([]fsDocument, 0, len(collections[col]))
			for _, d := range collections[col] {
				docs = append(docs, d)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(fsListResponse{Documents: docs})
			return
		}

		if len(parts) != 2 {
			http.NotFound(w, r)
			return
		}
		col, docID := parts[0], parts[1]

		switch r.Method {
		case http.MethodGet:
			doc, ok := collections[col][docID]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(doc)
		case http.MethodPatch:
			var doc fsDocument
			if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			doc.Name = "projects/" + projectID + "/databases/" + databaseID + "/documents/" + col + "/" + docID
			if collections[col] == nil {
				collections[col] = make(map[string]fsDocument)
			}
			collections[col][docID] = doc
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(doc)
		case http.MethodDelete:
			delete(collections[col], docID)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
}

func TestValidateProps(t *testing.T) {
	key, err := secretbox.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	otherKey, err := secretbox.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey other: %v", err)
	}
	saJSON := generateTestServiceAccountJSON(t, DefaultTokenURI)
	encSA, err := secretbox.Encrypt(saJSON, key)
	if err != nil {
		t.Fatalf("Encrypt SA: %v", err)
	}
	encBearer, err := secretbox.Encrypt(`{"accessToken":"ya29.test-token"}`, key)
	if err != nil {
		t.Fatalf("Encrypt bearer: %v", err)
	}
	encBadJSON, err := secretbox.Encrypt(`{"client_email":"bad-email"}`, key)
	if err != nil {
		t.Fatalf("Encrypt bad json: %v", err)
	}

	// Valid service account config
	if err := Validate(
		WithProjectID("tourify-prod-123"),
		WithDatabaseID("(default)"),
		WithCollectionPrefix("prod_"),
		WithEncryptedCredentials(encSA, "FIRESTORE_CREDENTIALS"),
		WithEncryptionKey(key),
		WithTimeout(10*time.Second),
	); err != nil {
		t.Fatalf("expected valid service account props, got %v", err)
	}

	// Valid bearer token config
	if err := Validate(
		WithProjectID("tourify-prod-123"),
		WithEncryptedCredentials(encBearer, "FIRESTORE_CREDENTIALS"),
		WithEncryptionKey(key),
	); err != nil {
		t.Fatalf("expected valid bearer token props, got %v", err)
	}

	// Valid loopback emulator config without credentials
	if err := Validate(
		WithProjectID("demo-tourify"),
		WithEndpoint("http://127.0.0.1:8080"),
	); err != nil {
		t.Fatalf("expected valid emulator props, got %v", err)
	}

	badCases := []struct {
		name string
		opts []Option
		want string
	}{
		{name: "missing projectId", opts: []Option{WithEndpoint("http://127.0.0.1:8080")}, want: "projectId"},
		{name: "invalid remote projectId", opts: []Option{WithProjectID("Bad_Project"), WithEncryptedCredentials(encBearer, "FIRESTORE_CREDENTIALS"), WithEncryptionKey(key)}, want: "projectId"},
		{name: "invalid databaseId slash", opts: []Option{WithProjectID("demo-tourify"), WithEndpoint("http://127.0.0.1:8080"), WithDatabaseID("a/b")}, want: "databaseId"},
		{name: "invalid collectionPrefix", opts: []Option{WithProjectID("demo-tourify"), WithEndpoint("http://127.0.0.1:8080"), WithCollectionPrefix("bad/prefix")}, want: "collectionPrefix"},
		{name: "insecure remote http endpoint", opts: []Option{WithProjectID("tourify-prod-123"), WithEndpoint("http://firestore.example.com"), WithEncryptedCredentials(encBearer, "FIRESTORE_CREDENTIALS"), WithEncryptionKey(key)}, want: "insecure http://"},
		{name: "endpoint secret query", opts: []Option{WithProjectID("tourify-prod-123"), WithEndpoint("https://firestore.googleapis.com?key=secret"), WithEncryptedCredentials(encBearer, "FIRESTORE_CREDENTIALS"), WithEncryptionKey(key)}, want: "secret query parameter"},
		{name: "plaintext credentials rejected", opts: []Option{WithProjectID("tourify-prod-123"), WithEncryptedCredentials(saJSON, "FIRESTORE_CREDENTIALS"), WithEncryptionKey(key)}, want: "must be encrypted"},
		{name: "missing encryption key", opts: []Option{WithProjectID("tourify-prod-123"), WithEncryptedCredentials(encSA, "FIRESTORE_CREDENTIALS")}, want: "SECRET_ENCRYPTION_KEY"},
		{name: "wrong encryption key", opts: []Option{WithProjectID("tourify-prod-123"), WithEncryptedCredentials(encSA, "FIRESTORE_CREDENTIALS"), WithEncryptionKey(otherKey)}, want: "decrypt"},
		{name: "malformed credentials json", opts: []Option{WithProjectID("tourify-prod-123"), WithEncryptedCredentials(encBadJSON, "FIRESTORE_CREDENTIALS"), WithEncryptionKey(key)}, want: "client_email"},
		{name: "remote missing credentials", opts: []Option{WithProjectID("tourify-prod-123")}, want: "requires encrypted credentials"},
		{name: "zero timeout", opts: []Option{WithProjectID("demo-tourify"), WithEndpoint("http://127.0.0.1:8080"), WithTimeout(0)}, want: "timeout"},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.opts...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate(%s): got %v, want substring %q", tc.name, err, tc.want)
			}
		})
	}
}

func TestFirestoreStoreEndToEndWithServiceAccountAndAuthService(t *testing.T) {
	const projectID = "tourify-test-123"
	const databaseID = "(default)"
	const issuedToken = "ya29.mock-oauth2-access-token"

	srv := startMockFirestoreAndOAuthServer(t, projectID, databaseID, issuedToken)
	defer srv.Close()

	key, err := secretbox.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	saJSON := generateTestServiceAccountJSON(t, srv.URL+"/oauth2/token")
	encSA, err := secretbox.Encrypt(saJSON, key)
	if err != nil {
		t.Fatalf("Encrypt SA: %v", err)
	}
	seedPath := filepath.Join("..", "..", "..", "site-config.json")

	st, err := New(
		WithProjectID(projectID),
		WithDatabaseID(databaseID),
		WithCollectionPrefix("test_"),
		WithEndpoint(srv.URL),
		WithEncryptedCredentials(encSA, "FIRESTORE_CREDENTIALS"),
		WithEncryptionKey(key),
		WithSeedConfigPath(seedPath),
	)
	if err != nil {
		t.Fatalf("firestore.New: %v", err)
	}
	defer st.Close()

	info := st.Info()
	if info.Driver != store.DriverFirestore || !info.Remote {
		t.Fatalf("unexpected Info: %+v", info)
	}

	// Verify seed loaded photos, packages, testimonials, settings
	pubCfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig: %v", err)
	}
	if pubCfg.Business.Name == "" || len(pubCfg.Photos) == 0 || len(pubCfg.Packages) == 0 || len(pubCfg.Testimonials) == 0 {
		t.Fatalf("expected seeded Firestore site config, got %+v", pubCfg.Business)
	}

	// Verify store-agnostic auth.Service works seamlessly over Firestore AdminRepository
	authSvc := auth.NewService(st)
	adminUser, _, err := authSvc.EnsureAdminUser("admin", "FirestorePass123!", true)
	if err != nil || adminUser != "admin" {
		t.Fatalf("EnsureAdminUser: user=%q err=%v", adminUser, err)
	}
	u, err := authSvc.AuthenticateAdmin("admin", "FirestorePass123!")
	if err != nil || u == nil {
		t.Fatalf("AuthenticateAdmin: user=%+v err=%v", u, err)
	}
	s1, err := authSvc.CreateSession(u.ID)
	if err != nil {
		t.Fatalf("CreateSession s1: %v", err)
	}
	s2, err := authSvc.CreateSession(u.ID)
	if err != nil {
		t.Fatalf("CreateSession s2: %v", err)
	}
	if err := authSvc.ChangeAdminPassword(u.ID, "FirestorePass123!", "NewFirestorePass456!"); err != nil {
		t.Fatalf("ChangeAdminPassword: %v", err)
	}
	if err := authSvc.DeleteOtherSessions(u.ID, s1); err != nil {
		t.Fatalf("DeleteOtherSessions: %v", err)
	}
	if got, _ := authSvc.GetSessionUser(s1); got == nil {
		t.Fatalf("kept session s1 should remain valid")
	}
	if got, _ := authSvc.GetSessionUser(s2); got != nil {
		t.Fatalf("other session s2 should be revoked")
	}

	// Verify booking CRUD, activity log, filtering, pagination, and soft delete
	created, err := st.CreateBooking(model.BookingInput{
		CustomerName:  "Lakshmi Narayana",
		CustomerPhone: "+91 98765 54321",
		CustomerEmail: "lakshmi@example.com",
		PackageID:     pubCfg.Packages[0].ID,
		TravelDate:    "2026-10-12",
		Guests:        5,
		Notes:         "Family boat trip",
	})
	if err != nil || created.ID <= 0 {
		t.Fatalf("CreateBooking: booking=%+v err=%v", created, err)
	}

	updated, err := st.UpdateBooking(created.ID, "confirmed", "Advance confirmed via UPI", "admin")
	if err != nil || updated.Status != "confirmed" || updated.AdminNoteCount != 1 || len(updated.Activities) != 1 {
		t.Fatalf("UpdateBooking: booking=%+v err=%v", updated, err)
	}

	page, err := st.ListBookingsPage(model.BookingQuery{Range: "all", Status: "confirmed", Page: 1, PageSize: 10})
	if err != nil || page.Total != 1 || page.Bookings[0].LatestAdminNote != "Advance confirmed via UPI" {
		t.Fatalf("ListBookingsPage: page=%+v err=%v", page, err)
	}

	if err := st.DeleteBooking(created.ID, "admin"); err != nil {
		t.Fatalf("DeleteBooking: %v", err)
	}
	if _, err := st.GetBookingByID(created.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for soft-deleted booking, got %v", err)
	}

	// Verify package creation, photo reference protection, and soft delete releasing photo
	photo, err := st.AddPhoto("assets/packages/images/fs-extra.jpg", "Firestore cover", "packages", "", false)
	if err != nil {
		t.Fatalf("AddPhoto: %v", err)
	}
	pkg, err := st.UpsertPackage("", model.Package{
		Name:     "Firestore Backwater Special",
		Duration: "1 Day",
		ImageID:  photo.ID,
		Active:   true,
	})
	if err != nil {
		t.Fatalf("UpsertPackage: %v", err)
	}
	if _, err := st.DeletePhoto(photo.ID); err == nil {
		t.Fatalf("expected error deleting photo referenced by live package")
	}
	if err := st.DeletePackage(pkg.ID, "admin"); err != nil {
		t.Fatalf("DeletePackage: %v", err)
	}
	if _, err := st.DeletePhoto(photo.ID); err != nil {
		t.Fatalf("expected photo referenced only by soft-deleted package to be deletable, got %v", err)
	}

	// Verify settings & testimonials CRUD
	demoFalse := false
	savedSettings, err := st.UpdateSettings(model.SettingsPayload{Demo: &demoFalse, Business: pubCfg.Business})
	if err != nil || savedSettings.Demo {
		t.Fatalf("UpdateSettings: %+v err=%v", savedSettings, err)
	}
	tItem, err := st.UpsertTestimonial("", model.Testimonial{Quote: "Smooth river journey!", Author: "Ramesh", Rating: 5, Active: true})
	if err != nil {
		t.Fatalf("UpsertTestimonial: %v", err)
	}
	if err := st.DeleteTestimonial(tItem.ID); err != nil {
		t.Fatalf("DeleteTestimonial: %v", err)
	}

	// Verify inline media asset (<= 512 KiB) and chunked media asset (> 512 KiB) round-trips
	smallImg := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0xAA, 0xBB}
	if err := st.SaveMediaAsset(model.MediaAsset{
		Filename:    "fs-small.png",
		ContentType: "image/png",
		Data:        smallImg,
	}); err != nil {
		t.Fatalf("SaveMediaAsset inline: %v", err)
	}
	gotSmall, err := st.GetMediaAsset("fs-small.png")
	if err != nil || !bytes.Equal(gotSmall.Data, smallImg) {
		t.Fatalf("GetMediaAsset inline: got=%+v err=%v", gotSmall, err)
	}

	largeImg := bytes.Repeat([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x11, 0x22, 0x33, 0x44}, (firestoreMediaChunkBytes*2/8)+37)
	if err := st.SaveMediaAsset(model.MediaAsset{
		Filename:    "fs-large.jpg",
		ContentType: "image/jpeg",
		Data:        largeImg,
	}); err != nil {
		t.Fatalf("SaveMediaAsset chunked: %v", err)
	}
	gotLarge, err := st.GetMediaAsset("fs-large.jpg")
	if err != nil || gotLarge.ContentType != "image/jpeg" || !bytes.Equal(gotLarge.Data, largeImg) {
		t.Fatalf("GetMediaAsset chunked mismatch: err=%v len=%d want=%d", err, len(gotLarge.Data), len(largeImg))
	}
	if err := st.DeleteMediaAsset("fs-large.jpg"); err != nil {
		t.Fatalf("DeleteMediaAsset chunked: %v", err)
	}
	if _, err := st.GetMediaAsset("fs-large.jpg"); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after chunked media delete, got %v", err)
	}
}
