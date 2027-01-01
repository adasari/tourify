package firestore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"boat-tourism/internal/model"
	"boat-tourism/internal/secretbox"
	"boat-tourism/internal/store"
)

var _ store.Store = (*Store)(nil)

// Store is the Google Cloud Firestore REST v1 implementation of store.Store.
type Store struct {
	client *restClient
	prefix string
	info   store.Info
	mu     sync.Mutex
}

// New validates functional options, verifies Firestore connectivity, seeds an empty database, and returns a Store.
func New(opts ...Option) (*Store, error) {
	props, err := store.ApplyOptions(DefaultProps(), opts...)
	if err != nil {
		return nil, err
	}

	client := newRESTClient(props)
	authSummary := "emulator (no auth)"
	switch props.resolvedCreds.Mode {
	case "service_account":
		src := props.CredentialsSource
		if src == "" {
			src = "config"
		}
		authSummary = fmt.Sprintf("encrypted service account via %s", src)
	case "bearer_token":
		src := props.CredentialsSource
		if src == "" {
			src = "config"
		}
		authSummary = fmt.Sprintf("encrypted bearer token via %s", src)
	}

	s := &Store{
		client: client,
		prefix: props.CollectionPrefix,
		info: store.Info{
			Driver:      Driver,
			DisplayName: "Google Cloud Firestore",
			Remote:      true,
			Target:      fmt.Sprintf("%s/projects/%s/databases/%s", secretbox.RedactURL(props.Endpoint), props.ProjectID, props.DatabaseID),
			AuthSummary: authSummary,
		},
	}

	ctx, cancel := client.ctx()
	defer cancel()
	if err := client.ping(ctx, s.col("meta")); err != nil {
		return nil, fmt.Errorf("connect firestore (%s): %w", s.info.Target, err)
	}

	if props.SeedConfigPath != "" {
		if err := s.seedIfEmpty(props.SeedConfigPath); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Info() store.Info { return s.info }
func (s *Store) Close() error     { return nil }

func (s *Store) col(name string) string {
	return s.prefix + name
}

type adminUserRecord struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"passwordHash"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type adminSessionRecord struct {
	TokenHash string `json:"tokenHash"`
	UserID    int64  `json:"userId"`
	CreatedAt string `json:"createdAt"`
	ExpiresAt string `json:"expiresAt"`
}

type photoRecord struct {
	model.Photo
	CreatedAt string `json:"createdAt"`
}

const firestoreMediaChunkBytes = 512 * 1024

type mediaAssetRecord struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
	ChunkCount  int    `json:"chunkCount"`
	DataBase64  string `json:"dataBase64,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

type mediaChunkRecord struct {
	Filename   string `json:"filename"`
	Index      int    `json:"index"`
	DataBase64 string `json:"dataBase64"`
}

type packageRecord struct {
	model.Package
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
	DeletedAt string `json:"deletedAt,omitempty"`
	DeletedBy string `json:"deletedBy,omitempty"`
}

type testimonialRecord struct {
	model.Testimonial
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type bookingRecord struct {
	model.Booking
	DeletedAt string `json:"deletedAt,omitempty"`
	DeletedBy string `json:"deletedBy,omitempty"`
}

type countersRecord struct {
	NextAdminUserID int64 `json:"nextAdminUserId"`
	NextBookingID   int64 `json:"nextBookingId"`
	NextActivityID  int64 `json:"nextActivityId"`
}

func encodeRecord(v any, extra map[string]fsValue) (map[string]fsValue, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	fields := map[string]fsValue{
		"payload": fsString(string(raw)),
	}
	for k, val := range extra {
		fields[k] = val
	}
	return fields, nil
}

func decodeRecord[T any](doc *fsDocument) (*T, error) {
	raw := getFieldString(doc.Fields, "payload")
	if raw == "" {
		return nil, errors.New("firestore document missing payload field")
	}
	var out T
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Store) nextCounterLocked(ctx context.Context, kind string) (int64, error) {
	var c countersRecord
	doc, found, err := s.client.getDoc(ctx, s.col("meta"), "counters")
	if err != nil {
		return 0, err
	}
	if found {
		if parsed, decErr := decodeRecord[countersRecord](doc); decErr == nil {
			c = *parsed
		}
	}
	var next int64
	switch kind {
	case "admin":
		c.NextAdminUserID++
		next = c.NextAdminUserID
	case "booking":
		c.NextBookingID++
		next = c.NextBookingID
	case "activity":
		c.NextActivityID++
		next = c.NextActivityID
	default:
		return 0, fmt.Errorf("unknown counter %q", kind)
	}
	fields, err := encodeRecord(c, map[string]fsValue{
		"updatedAt": fsString(store.NowISO()),
	})
	if err != nil {
		return 0, err
	}
	if err := s.client.setDoc(ctx, s.col("meta"), "counters", fields); err != nil {
		return 0, err
	}
	return next, nil
}

func (s *Store) seedIfEmpty(seedConfigPath string) error {
	ctx, cancel := s.client.ctx()
	defer cancel()

	_, found, err := s.client.getDoc(ctx, s.col("meta"), "settings")
	if err != nil {
		return err
	}
	if found {
		return nil
	}

	seed, err := store.LoadSeedConfig(seedConfigPath)
	if err != nil {
		return err
	}
	ts := store.NowISO()
	settings := model.SiteSettings{
		Demo:     seed.Demo,
		Business: seed.Business,
		Labels:   seed.Labels,
		Theme:    seed.Theme,
		Features: seed.Features,
		Sections: seed.Sections,
	}
	settingsFields, err := encodeRecord(settings, map[string]fsValue{
		"businessName": fsString(settings.Business.Name),
		"updatedAt":    fsString(ts),
	})
	if err != nil {
		return err
	}
	if err := s.client.setDoc(ctx, s.col("meta"), "settings", settingsFields); err != nil {
		return err
	}

	for i, photo := range seed.Photos {
		if photo.Folder == "" {
			photo.Folder = "home"
		}
		photo.Category = strings.TrimSpace(photo.Category)
		photo.SortOrder = i
		rec := photoRecord{Photo: photo, CreatedAt: ts}
		fields, err := encodeRecord(rec, map[string]fsValue{
			"id":        fsString(photo.ID),
			"folder":    fsString(photo.Folder),
			"enabled":   fsBool(photo.Enabled),
			"sortOrder": fsInt(int64(i)),
		})
		if err != nil {
			return err
		}
		if err := s.client.setDoc(ctx, s.col("photos"), photo.ID, fields); err != nil {
			return err
		}
	}

	for i, item := range seed.Testimonials {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = fmt.Sprintf("review-%d", i+1)
		}
		item.ID = id
		item.Quote = strings.TrimSpace(item.Quote)
		item.Author = strings.TrimSpace(item.Author)
		item.Meta = strings.TrimSpace(item.Meta)
		if item.Rating < 0 || item.Rating > 5 {
			item.Rating = 5
		}
		item.SortOrder = i
		rec := testimonialRecord{Testimonial: item, CreatedAt: ts, UpdatedAt: ts}
		fields, err := encodeRecord(rec, map[string]fsValue{
			"id":        fsString(item.ID),
			"active":    fsBool(item.Active),
			"sortOrder": fsInt(int64(i)),
		})
		if err != nil {
			return err
		}
		if err := s.client.setDoc(ctx, s.col("testimonials"), item.ID, fields); err != nil {
			return err
		}
	}

	for i, pkg := range seed.Packages {
		if pkg.PackageType == "" {
			pkg.PackageType = "sightseeing"
		}
		if pkg.Persons < 1 {
			pkg.Persons = 1
		}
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
		pkg.Active = true
		pkg.SortOrder = i
		rec := packageRecord{Package: pkg, CreatedAt: ts, UpdatedAt: ts}
		fields, err := encodeRecord(rec, map[string]fsValue{
			"id":        fsString(pkg.ID),
			"name":      fsString(pkg.Name),
			"active":    fsBool(pkg.Active),
			"deletedAt": fsString(""),
			"sortOrder": fsInt(int64(i)),
		})
		if err != nil {
			return err
		}
		if err := s.client.setDoc(ctx, s.col("packages"), pkg.ID, fields); err != nil {
			return err
		}
	}

	return nil
}

func (s *Store) listAdminUsers(ctx context.Context) ([]adminUserRecord, error) {
	docs, err := s.client.listDocs(ctx, s.col("admin_users"))
	if err != nil {
		return nil, err
	}
	users := make([]adminUserRecord, 0, len(docs))
	for _, doc := range docs {
		u, err := decodeRecord[adminUserRecord](&doc)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].ID < users[j].ID })
	return users, nil
}

func (s *Store) saveAdminUser(ctx context.Context, u adminUserRecord) error {
	fields, err := encodeRecord(u, map[string]fsValue{
		"username":  fsString(u.Username),
		"updatedAt": fsString(u.UpdatedAt),
	})
	if err != nil {
		return err
	}
	return s.client.setDoc(ctx, s.col("admin_users"), strconv.FormatInt(u.ID, 10), fields)
}

func (s *Store) GetAdminUserByUsername(username string) (*model.AdminUserRecord, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	target := strings.TrimSpace(username)
	users, err := s.listAdminUsers(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		if u.Username == target {
			return &model.AdminUserRecord{
				ID:           u.ID,
				Username:     u.Username,
				PasswordHash: u.PasswordHash,
				CreatedAt:    u.CreatedAt,
				UpdatedAt:    u.UpdatedAt,
			}, nil
		}
	}
	return nil, nil
}

func (s *Store) GetAdminUserByID(id int64) (*model.AdminUserRecord, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	doc, found, err := s.client.getDoc(ctx, s.col("admin_users"), strconv.FormatInt(id, 10))
	if err != nil || !found {
		return nil, err
	}
	u, err := decodeRecord[adminUserRecord](doc)
	if err != nil {
		return nil, err
	}
	return &model.AdminUserRecord{
		ID:           u.ID,
		Username:     u.Username,
		PasswordHash: u.PasswordHash,
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
	}, nil
}

func (s *Store) GetFirstAdminUser() (*model.AdminUserRecord, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	users, err := s.listAdminUsers(ctx)
	if err != nil || len(users) == 0 {
		return nil, err
	}
	u := users[0]
	return &model.AdminUserRecord{
		ID:           u.ID,
		Username:     u.Username,
		PasswordHash: u.PasswordHash,
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
	}, nil
}

func (s *Store) CreateAdminUser(username, passwordHash, createdAt string) (*model.AdminUserRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := s.client.ctx()
	defer cancel()

	id, err := s.nextCounterLocked(ctx, "admin")
	if err != nil {
		return nil, err
	}
	rec := adminUserRecord{
		ID:           id,
		Username:     username,
		PasswordHash: passwordHash,
		CreatedAt:    createdAt,
		UpdatedAt:    createdAt,
	}
	if err := s.saveAdminUser(ctx, rec); err != nil {
		return nil, err
	}
	return &model.AdminUserRecord{
		ID:           rec.ID,
		Username:     rec.Username,
		PasswordHash: rec.PasswordHash,
		CreatedAt:    rec.CreatedAt,
		UpdatedAt:    rec.UpdatedAt,
	}, nil
}

func (s *Store) UpdateAdminPasswordHash(userID int64, passwordHash, updatedAt string) error {
	ctx, cancel := s.client.ctx()
	defer cancel()

	doc, found, err := s.client.getDoc(ctx, s.col("admin_users"), strconv.FormatInt(userID, 10))
	if err != nil {
		return err
	}
	if !found {
		return model.ErrNotFound
	}
	u, err := decodeRecord[adminUserRecord](doc)
	if err != nil {
		return err
	}
	u.PasswordHash = passwordHash
	u.UpdatedAt = updatedAt
	return s.saveAdminUser(ctx, *u)
}

func (s *Store) CreateAdminSession(session model.AdminSessionRecord) error {
	ctx, cancel := s.client.ctx()
	defer cancel()

	rec := adminSessionRecord{
		TokenHash: session.TokenHash,
		UserID:    session.UserID,
		CreatedAt: session.CreatedAt,
		ExpiresAt: session.ExpiresAt,
	}
	fields, err := encodeRecord(rec, map[string]fsValue{
		"userId":    fsInt(session.UserID),
		"expiresAt": fsString(session.ExpiresAt),
	})
	if err != nil {
		return err
	}
	return s.client.setDoc(ctx, s.col("admin_sessions"), rec.TokenHash, fields)
}

func (s *Store) GetAdminSession(tokenHash string) (*model.AdminSessionRecord, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	doc, found, err := s.client.getDoc(ctx, s.col("admin_sessions"), tokenHash)
	if err != nil || !found {
		return nil, err
	}
	sess, err := decodeRecord[adminSessionRecord](doc)
	if err != nil {
		return nil, err
	}
	return &model.AdminSessionRecord{
		TokenHash: sess.TokenHash,
		UserID:    sess.UserID,
		CreatedAt: sess.CreatedAt,
		ExpiresAt: sess.ExpiresAt,
	}, nil
}

func (s *Store) DeleteAdminSession(tokenHash string) error {
	ctx, cancel := s.client.ctx()
	defer cancel()
	return s.client.deleteDoc(ctx, s.col("admin_sessions"), tokenHash)
}

func (s *Store) DeleteExpiredAdminSessions(nowISO string) error {
	ctx, cancel := s.client.ctx()
	defer cancel()

	docs, err := s.client.listDocs(ctx, s.col("admin_sessions"))
	if err != nil {
		return err
	}
	for _, doc := range docs {
		sess, err := decodeRecord[adminSessionRecord](&doc)
		if err != nil {
			continue
		}
		if sess.ExpiresAt <= nowISO {
			if err := s.client.deleteDoc(ctx, s.col("admin_sessions"), sess.TokenHash); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) DeleteOtherAdminSessions(userID int64, keepTokenHash string) error {
	ctx, cancel := s.client.ctx()
	defer cancel()

	docs, err := s.client.listDocs(ctx, s.col("admin_sessions"))
	if err != nil {
		return err
	}
	for _, doc := range docs {
		sess, err := decodeRecord[adminSessionRecord](&doc)
		if err != nil {
			continue
		}
		if sess.UserID == userID && (keepTokenHash == "" || sess.TokenHash != keepTokenHash) {
			if err := s.client.deleteDoc(ctx, s.col("admin_sessions"), sess.TokenHash); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) GetSettings() (*model.SiteSettings, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	doc, found, err := s.client.getDoc(ctx, s.col("meta"), "settings")
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, model.ErrNotFound
	}
	settings, err := decodeRecord[model.SiteSettings](doc)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(settings.Business.LogoIcon) == "" {
		settings.Business.LogoIcon = "boat"
	}
	if len(settings.Features.PackageCategories) == 0 {
		settings.Features.PackageCategories = model.DefaultPackageCategories()
	}
	if settings.Features.BookingMaxGuests < 1 {
		settings.Features.BookingMaxGuests = 50
	}
	if len(settings.Sections) == 0 {
		settings.Sections = model.DefaultSiteSections()
	}
	return settings, nil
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

	updated := model.SiteSettings{
		Demo:     demo,
		Business: next,
		Labels:   nextLabels,
		Theme:    nextTheme,
		Features: nextFeatures,
		Sections: nextSections,
	}
	fields, err := encodeRecord(updated, map[string]fsValue{
		"businessName": fsString(updated.Business.Name),
		"updatedAt":    fsString(store.NowISO()),
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := s.client.ctx()
	defer cancel()
	if err := s.client.setDoc(ctx, s.col("meta"), "settings", fields); err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *Store) listPhotoRecords(ctx context.Context) ([]photoRecord, error) {
	docs, err := s.client.listDocs(ctx, s.col("photos"))
	if err != nil {
		return nil, err
	}
	records := make([]photoRecord, 0, len(docs))
	for _, doc := range docs {
		rec, err := decodeRecord[photoRecord](&doc)
		if err != nil {
			return nil, err
		}
		records = append(records, *rec)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].SortOrder != records[j].SortOrder {
			return records[i].SortOrder < records[j].SortOrder
		}
		return records[i].CreatedAt < records[j].CreatedAt
	})
	return records, nil
}

func (s *Store) savePhotoRecord(ctx context.Context, rec photoRecord) error {
	fields, err := encodeRecord(rec, map[string]fsValue{
		"id":        fsString(rec.ID),
		"folder":    fsString(rec.Folder),
		"enabled":   fsBool(rec.Enabled),
		"sortOrder": fsInt(int64(rec.SortOrder)),
	})
	if err != nil {
		return err
	}
	return s.client.setDoc(ctx, s.col("photos"), rec.ID, fields)
}

func (s *Store) ListPhotos() ([]model.Photo, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	records, err := s.listPhotoRecords(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.Photo, len(records))
	for i, r := range records {
		out[i] = r.Photo
	}
	return out, nil
}

func (s *Store) AddPhoto(src, alt, folder, category string, enabled bool) (*model.Photo, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	existing, err := s.listPhotoRecords(ctx)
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
		ID:       store.SlugID(alt, "photo"),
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
	p.SortOrder = nextOrder
	rec := photoRecord{Photo: p, CreatedAt: store.NowISO()}
	if err := s.savePhotoRecord(ctx, rec); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) UpdatePhoto(id string, alt, folder, category *string, enabled *bool) (*model.Photo, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	records, err := s.listPhotoRecords(ctx)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range records {
		if records[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, model.ErrNotFound
	}
	rec := records[idx]
	if alt != nil {
		rec.Alt = *alt
	}
	if folder != nil {
		rec.Folder = *folder
	}
	if category != nil {
		rec.Category = *category
	}
	if enabled != nil {
		rec.Enabled = *enabled
	}
	if err := model.ValidatePhoto(&rec.Photo); err != nil {
		return nil, err
	}
	if !rec.Enabled {
		otherEnabled := 0
		for _, item := range records {
			if item.ID != id && item.Enabled {
				otherEnabled++
			}
		}
		if otherEnabled < 1 {
			return nil, errors.New("Keep at least one photo enabled for the homepage.")
		}
	}
	if err := s.savePhotoRecord(ctx, rec); err != nil {
		return nil, err
	}
	return &rec.Photo, nil
}

func (s *Store) ReorderPhotos(ids []string) ([]model.Photo, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	existing, err := s.listPhotoRecords(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(existing) {
		return nil, errors.New("Invalid photo order.")
	}
	byID := make(map[string]photoRecord, len(existing))
	for _, r := range existing {
		byID[r.ID] = r
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, ok := byID[id]; !ok || seen[id] {
			return nil, errors.New("Invalid photo order.")
		}
		seen[id] = true
	}
	for i, id := range ids {
		rec := byID[id]
		rec.SortOrder = i
		if err := s.savePhotoRecord(ctx, rec); err != nil {
			return nil, err
		}
	}
	return s.ListPhotos()
}

func (s *Store) DeletePhoto(id string) (*model.Photo, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	records, err := s.listPhotoRecords(ctx)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range records {
		if records[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, model.ErrNotFound
	}
	if len(records) <= 1 {
		return nil, errors.New("Keep at least one photo on the website.")
	}
	pkgs, err := s.listPackageRecords(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, pkg := range pkgs {
		if pkg.DeletedAt == "" && pkg.ImageID == id {
			return nil, fmt.Errorf("Photo is used by package %q. Choose another photo for that package first.", pkg.Name)
		}
	}
	target := records[idx]
	if target.Enabled {
		otherEnabled := 0
		for _, item := range records {
			if item.ID != id && item.Enabled {
				otherEnabled++
			}
		}
		if otherEnabled < 1 {
			return nil, errors.New("Enable another homepage photo before removing this one.")
		}
	}
	if err := s.client.deleteDoc(ctx, s.col("photos"), id); err != nil {
		return nil, err
	}
	return &target.Photo, nil
}

func mediaChunkDocID(filename string, index int) string {
	return fmt.Sprintf("%s__%d", filename, index)
}

func (s *Store) SaveMediaAsset(asset model.MediaAsset) error {
	clean, err := model.ValidateMediaAsset(asset)
	if err != nil {
		return err
	}
	createdAt := strings.TrimSpace(clean.CreatedAt)
	if createdAt == "" {
		createdAt = store.NowISO()
	}

	ctx, cancel := s.client.ctx()
	defer cancel()

	prevChunks := 0
	if existingDoc, found, err := s.client.getDoc(ctx, s.col("media_assets"), clean.Filename); err == nil && found {
		if prev, decErr := decodeRecord[mediaAssetRecord](existingDoc); decErr == nil {
			prevChunks = prev.ChunkCount
		}
	}

	rec := mediaAssetRecord{
		Filename:    clean.Filename,
		ContentType: clean.ContentType,
		SizeBytes:   clean.SizeBytes,
		CreatedAt:   createdAt,
	}
	if len(clean.Data) <= firestoreMediaChunkBytes {
		rec.DataBase64 = base64.StdEncoding.EncodeToString(clean.Data)
		rec.ChunkCount = 0
	} else {
		chunkCount := (len(clean.Data) + firestoreMediaChunkBytes - 1) / firestoreMediaChunkBytes
		rec.ChunkCount = chunkCount
		for i := 0; i < chunkCount; i++ {
			start := i * firestoreMediaChunkBytes
			end := start + firestoreMediaChunkBytes
			if end > len(clean.Data) {
				end = len(clean.Data)
			}
			chunk := mediaChunkRecord{
				Filename:   clean.Filename,
				Index:      i,
				DataBase64: base64.StdEncoding.EncodeToString(clean.Data[start:end]),
			}
			fields, err := encodeRecord(chunk, map[string]fsValue{
				"filename": fsString(clean.Filename),
				"index":    fsInt(int64(i)),
			})
			if err != nil {
				return err
			}
			if err := s.client.setDoc(ctx, s.col("media_asset_chunks"), mediaChunkDocID(clean.Filename, i), fields); err != nil {
				return err
			}
		}
	}

	fields, err := encodeRecord(rec, map[string]fsValue{
		"filename":    fsString(rec.Filename),
		"contentType": fsString(rec.ContentType),
		"sizeBytes":   fsInt(rec.SizeBytes),
		"chunkCount":  fsInt(int64(rec.ChunkCount)),
	})
	if err != nil {
		return err
	}
	if err := s.client.setDoc(ctx, s.col("media_assets"), rec.Filename, fields); err != nil {
		return err
	}
	for i := rec.ChunkCount; i < prevChunks; i++ {
		_ = s.client.deleteDoc(ctx, s.col("media_asset_chunks"), mediaChunkDocID(rec.Filename, i))
	}
	return nil
}

func (s *Store) GetMediaAsset(filename string) (*model.MediaAsset, error) {
	clean, err := model.ValidateMediaFilename(filename)
	if err != nil {
		return nil, model.ErrNotFound
	}
	ctx, cancel := s.client.ctx()
	defer cancel()

	doc, found, err := s.client.getDoc(ctx, s.col("media_assets"), clean)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, model.ErrNotFound
	}
	rec, err := decodeRecord[mediaAssetRecord](doc)
	if err != nil {
		return nil, err
	}

	var data []byte
	if rec.ChunkCount == 0 {
		data, err = base64.StdEncoding.DecodeString(rec.DataBase64)
		if err != nil {
			return nil, fmt.Errorf("decode media asset %q: %w", clean, err)
		}
	} else {
		data = make([]byte, 0, rec.SizeBytes)
		for i := 0; i < rec.ChunkCount; i++ {
			chunkDoc, chunkFound, err := s.client.getDoc(ctx, s.col("media_asset_chunks"), mediaChunkDocID(clean, i))
			if err != nil {
				return nil, err
			}
			if !chunkFound {
				return nil, model.ErrNotFound
			}
			chunk, err := decodeRecord[mediaChunkRecord](chunkDoc)
			if err != nil {
				return nil, err
			}
			part, err := base64.StdEncoding.DecodeString(chunk.DataBase64)
			if err != nil {
				return nil, fmt.Errorf("decode media asset chunk %q[%d]: %w", clean, i, err)
			}
			data = append(data, part...)
		}
	}
	ct := rec.ContentType
	if ct == "" {
		ct = model.ContentTypeForMediaFilename(clean)
	}
	return &model.MediaAsset{
		Filename:    clean,
		ContentType: ct,
		Data:        data,
		SizeBytes:   int64(len(data)),
		CreatedAt:   rec.CreatedAt,
	}, nil
}

func (s *Store) DeleteMediaAsset(filename string) error {
	clean, err := model.ValidateMediaFilename(filename)
	if err != nil {
		return nil
	}
	ctx, cancel := s.client.ctx()
	defer cancel()

	if doc, found, err := s.client.getDoc(ctx, s.col("media_assets"), clean); err == nil && found {
		if rec, decErr := decodeRecord[mediaAssetRecord](doc); decErr == nil {
			for i := 0; i < rec.ChunkCount; i++ {
				_ = s.client.deleteDoc(ctx, s.col("media_asset_chunks"), mediaChunkDocID(clean, i))
			}
		}
	}
	return s.client.deleteDoc(ctx, s.col("media_assets"), clean)
}

func (s *Store) listPackageRecords(ctx context.Context, includeDeleted bool) ([]packageRecord, error) {
	docs, err := s.client.listDocs(ctx, s.col("packages"))
	if err != nil {
		return nil, err
	}
	records := make([]packageRecord, 0, len(docs))
	for _, doc := range docs {
		rec, err := decodeRecord[packageRecord](&doc)
		if err != nil {
			return nil, err
		}
		if !includeDeleted && rec.DeletedAt != "" {
			continue
		}
		if rec.PackageType == "" {
			rec.PackageType = "sightseeing"
		}
		if rec.Persons < 1 {
			rec.Persons = 1
		}
		if rec.Pricing == nil {
			rec.Pricing = []model.PriceTier{}
		}
		if rec.Highlights == nil {
			rec.Highlights = []string{}
		}
		if rec.Exclusions == nil {
			rec.Exclusions = []string{}
		}
		if rec.Itinerary == nil {
			rec.Itinerary = []model.ItineraryDay{}
		}
		records = append(records, *rec)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].SortOrder != records[j].SortOrder {
			return records[i].SortOrder < records[j].SortOrder
		}
		return records[i].CreatedAt < records[j].CreatedAt
	})
	return records, nil
}

func (s *Store) savePackageRecord(ctx context.Context, rec packageRecord) error {
	fields, err := encodeRecord(rec, map[string]fsValue{
		"id":        fsString(rec.ID),
		"name":      fsString(rec.Name),
		"active":    fsBool(rec.Active),
		"deletedAt": fsString(rec.DeletedAt),
		"sortOrder": fsInt(int64(rec.SortOrder)),
	})
	if err != nil {
		return err
	}
	return s.client.setDoc(ctx, s.col("packages"), rec.ID, fields)
}

func (s *Store) ListPackages(activeOnly bool) ([]model.Package, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	records, err := s.listPackageRecords(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]model.Package, 0, len(records))
	for _, r := range records {
		if activeOnly && !r.Active {
			continue
		}
		out = append(out, r.Package)
	}
	return out, nil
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

	ctx, cancel := s.client.ctx()
	defer cancel()

	existing, err := s.listPackageRecords(ctx, false)
	if err != nil {
		return nil, err
	}

	var (
		exists      bool
		existingRec packageRecord
	)
	if id != "" {
		for _, r := range existing {
			if r.ID == id {
				exists = true
				existingRec = r
				break
			}
		}
		if !exists {
			return nil, model.ErrNotFound
		}
		input.ID = id
	} else {
		if len(existing) >= model.MaxPackages {
			return nil, fmt.Errorf("You can keep up to %d packages.", model.MaxPackages)
		}
		input.ID = store.SlugID(input.Name, "pkg")
	}

	features := model.DefaultSiteFeatures()
	if settings, sErr := s.GetSettings(); sErr == nil && settings != nil {
		features = settings.Features
	}
	if err := model.ValidatePackageWithFeatures(&input, photoIDs, features); err != nil {
		return nil, err
	}

	if exists && existingRec.Active && !input.Active {
		otherActive := 0
		for _, r := range existing {
			if r.ID != input.ID && r.Active {
				otherActive++
			}
		}
		if otherActive < 1 {
			return nil, errors.New("Keep at least one active package visible on the website.")
		}
	}

	ts := store.NowISO()
	rec := packageRecord{Package: input, UpdatedAt: ts}
	if exists {
		rec.SortOrder = existingRec.SortOrder
		rec.CreatedAt = existingRec.CreatedAt
	} else {
		nextOrder := 0
		for _, r := range existing {
			if r.SortOrder >= nextOrder {
				nextOrder = r.SortOrder + 1
			}
		}
		rec.SortOrder = nextOrder
		rec.CreatedAt = ts
	}
	if err := s.savePackageRecord(ctx, rec); err != nil {
		return nil, err
	}
	return &rec.Package, nil
}

func (s *Store) ReorderPackages(ids []string) ([]model.Package, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	existing, err := s.listPackageRecords(ctx, false)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(existing) {
		return nil, errors.New("Invalid package order.")
	}
	byID := make(map[string]packageRecord, len(existing))
	for _, r := range existing {
		byID[r.ID] = r
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, ok := byID[id]; !ok || seen[id] {
			return nil, errors.New("Invalid package order.")
		}
		seen[id] = true
	}
	for i, id := range ids {
		rec := byID[id]
		rec.SortOrder = i
		if err := s.savePackageRecord(ctx, rec); err != nil {
			return nil, err
		}
	}
	return s.ListPackages(false)
}

func (s *Store) DeletePackage(id, deletedBy string) error {
	cleanBy := strings.TrimSpace(deletedBy)
	if cleanBy == "" {
		cleanBy = "admin"
	}
	ctx, cancel := s.client.ctx()
	defer cancel()

	existing, err := s.listPackageRecords(ctx, false)
	if err != nil {
		return err
	}
	idx := -1
	for i := range existing {
		if existing[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return model.ErrNotFound
	}
	if len(existing) <= 1 {
		return errors.New("Keep at least one package on the website.")
	}
	target := existing[idx]
	if target.Active {
		otherActive := 0
		for _, r := range existing {
			if r.ID != id && r.Active {
				otherActive++
			}
		}
		if otherActive < 1 {
			return errors.New("Activate another package before deleting this one.")
		}
	}
	ts := store.NowISO()
	target.Active = false
	target.DeletedAt = ts
	target.DeletedBy = cleanBy
	target.UpdatedAt = ts
	return s.savePackageRecord(ctx, target)
}

func (s *Store) listTestimonialRecords(ctx context.Context) ([]testimonialRecord, error) {
	docs, err := s.client.listDocs(ctx, s.col("testimonials"))
	if err != nil {
		return nil, err
	}
	records := make([]testimonialRecord, 0, len(docs))
	for _, doc := range docs {
		rec, err := decodeRecord[testimonialRecord](&doc)
		if err != nil {
			return nil, err
		}
		records = append(records, *rec)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].SortOrder != records[j].SortOrder {
			return records[i].SortOrder < records[j].SortOrder
		}
		return records[i].CreatedAt < records[j].CreatedAt
	})
	return records, nil
}

func (s *Store) saveTestimonialRecord(ctx context.Context, rec testimonialRecord) error {
	fields, err := encodeRecord(rec, map[string]fsValue{
		"id":        fsString(rec.ID),
		"active":    fsBool(rec.Active),
		"sortOrder": fsInt(int64(rec.SortOrder)),
	})
	if err != nil {
		return err
	}
	return s.client.setDoc(ctx, s.col("testimonials"), rec.ID, fields)
}

func (s *Store) ListTestimonials(activeOnly bool) ([]model.Testimonial, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	records, err := s.listTestimonialRecords(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.Testimonial, 0, len(records))
	for _, r := range records {
		if activeOnly && !r.Active {
			continue
		}
		out = append(out, r.Testimonial)
	}
	return out, nil
}

func (s *Store) UpsertTestimonial(id string, input model.Testimonial) (*model.Testimonial, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	existing, err := s.listTestimonialRecords(ctx)
	if err != nil {
		return nil, err
	}
	var (
		exists      bool
		existingRec testimonialRecord
	)
	if id != "" {
		input.ID = id
		for _, r := range existing {
			if r.ID == id {
				exists = true
				existingRec = r
				break
			}
		}
		if !exists {
			return nil, model.ErrNotFound
		}
	} else {
		if len(existing) >= model.MaxTestimonials {
			return nil, fmt.Errorf("You can keep up to %d testimonials. Remove an older one first.", model.MaxTestimonials)
		}
		if strings.TrimSpace(input.ID) == "" {
			base := input.Author
			if strings.TrimSpace(base) == "" {
				base = "review"
			}
			input.ID = store.SlugID(base, "review")
		}
	}
	if err := model.ValidateTestimonial(&input); err != nil {
		return nil, err
	}

	ts := store.NowISO()
	rec := testimonialRecord{Testimonial: input, UpdatedAt: ts}
	if exists {
		rec.SortOrder = existingRec.SortOrder
		rec.CreatedAt = existingRec.CreatedAt
	} else {
		nextOrder := 0
		for _, r := range existing {
			if r.SortOrder >= nextOrder {
				nextOrder = r.SortOrder + 1
			}
		}
		rec.SortOrder = nextOrder
		rec.CreatedAt = ts
	}
	if err := s.saveTestimonialRecord(ctx, rec); err != nil {
		return nil, err
	}
	return &rec.Testimonial, nil
}

func (s *Store) ReorderTestimonials(ids []string) ([]model.Testimonial, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	existing, err := s.listTestimonialRecords(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(existing) {
		return nil, errors.New("Invalid testimonial order.")
	}
	byID := make(map[string]testimonialRecord, len(existing))
	for _, r := range existing {
		byID[r.ID] = r
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, ok := byID[id]; !ok || seen[id] {
			return nil, errors.New("Invalid testimonial order.")
		}
		seen[id] = true
	}
	for i, id := range ids {
		rec := byID[id]
		rec.SortOrder = i
		if err := s.saveTestimonialRecord(ctx, rec); err != nil {
			return nil, err
		}
	}
	return s.ListTestimonials(false)
}

func (s *Store) DeleteTestimonial(id string) error {
	ctx, cancel := s.client.ctx()
	defer cancel()

	_, found, err := s.client.getDoc(ctx, s.col("testimonials"), id)
	if err != nil {
		return err
	}
	if !found {
		return model.ErrNotFound
	}
	return s.client.deleteDoc(ctx, s.col("testimonials"), id)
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

func (s *Store) listBookingRecords(ctx context.Context, includeDeleted bool) ([]bookingRecord, error) {
	docs, err := s.client.listDocs(ctx, s.col("bookings"))
	if err != nil {
		return nil, err
	}
	records := make([]bookingRecord, 0, len(docs))
	for _, doc := range docs {
		rec, err := decodeRecord[bookingRecord](&doc)
		if err != nil {
			return nil, err
		}
		if !includeDeleted && rec.DeletedAt != "" {
			continue
		}
		records = append(records, *rec)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].CreatedAt != records[j].CreatedAt {
			return records[i].CreatedAt > records[j].CreatedAt
		}
		return records[i].ID > records[j].ID
	})
	return records, nil
}

func (s *Store) saveBookingRecord(ctx context.Context, rec bookingRecord) error {
	fields, err := encodeRecord(rec, map[string]fsValue{
		"reference":  fsString(rec.Reference),
		"status":     fsString(rec.Status),
		"travelDate": fsString(rec.TravelDate),
		"deletedAt":  fsString(rec.DeletedAt),
		"createdAt":  fsString(rec.CreatedAt),
	})
	if err != nil {
		return err
	}
	return s.client.setDoc(ctx, s.col("bookings"), strconv.FormatInt(rec.ID, 10), fields)
}

func summarizeBookingNotes(b *model.Booking) {
	b.AdminNoteCount = 0
	b.LatestAdminNote = ""
	for _, a := range b.Activities {
		if a.Note != "" {
			b.AdminNoteCount++
			if b.LatestAdminNote == "" {
				b.LatestAdminNote = a.Note
			}
		}
	}
}

func (s *Store) CreateBooking(in model.BookingInput) (*model.Booking, error) {
	maxGuests := 50
	if settings, sErr := s.GetSettings(); sErr == nil && settings != nil && settings.Features.BookingMaxGuests > 0 {
		maxGuests = settings.Features.BookingMaxGuests
	}
	if err := model.ValidateBookingInputWithMax(&in, maxGuests); err != nil {
		return nil, err
	}

	pkgID := ""
	pkgName := "Help me choose"
	if in.PackageID != "help" {
		pkgs, err := s.ListPackages(true)
		if err != nil {
			return nil, err
		}
		found := false
		for _, p := range pkgs {
			if p.ID == in.PackageID {
				pkgID = p.ID
				pkgName = p.Name
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("The selected package is no longer available. Please choose another package.")
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := s.client.ctx()
	defer cancel()

	id, err := s.nextCounterLocked(ctx, "booking")
	if err != nil {
		return nil, err
	}
	rec := bookingRecord{
		Booking: model.Booking{
			ID:            id,
			Reference:     store.BookingReference(),
			CustomerName:  in.CustomerName,
			CustomerPhone: in.CustomerPhone,
			CustomerEmail: in.CustomerEmail,
			PackageID:     pkgID,
			PackageName:   pkgName,
			TravelDate:    in.TravelDate,
			Guests:        in.Guests,
			Notes:         in.Notes,
			Status:        "pending",
			CreatedAt:     store.NowISO(),
			Activities:    []model.BookingActivity{},
		},
	}
	if err := s.saveBookingRecord(ctx, rec); err != nil {
		return nil, err
	}
	return &rec.Booking, nil
}

func (s *Store) ListBookings(rangeFilter, statusFilter string) ([]model.Booking, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	q := model.NormalizeBookingQuery(model.BookingQuery{
		Range:  rangeFilter,
		Status: statusFilter,
	})
	records, err := s.listBookingRecords(ctx, false)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]model.Booking, 0, len(records))
	for _, r := range records {
		b := r.Booking
		summarizeBookingNotes(&b)
		b.Activities = nil
		if store.MatchesBookingQuery(b, q, now) {
			out = append(out, b)
		}
	}
	return out, nil
}

func (s *Store) ListBookingsPage(query model.BookingQuery) (*model.BookingPage, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	nq := model.NormalizeBookingQuery(query)
	records, err := s.listBookingRecords(ctx, false)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	matched := make([]model.Booking, 0, len(records))
	for _, r := range records {
		b := r.Booking
		summarizeBookingNotes(&b)
		b.Activities = nil
		if store.MatchesBookingQuery(b, nq, now) {
			matched = append(matched, b)
		}
	}

	total := len(matched)
	totalPages := (total + nq.PageSize - 1) / nq.PageSize
	if totalPages < 1 {
		totalPages = 1
	}
	page := nq.Page
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * nq.PageSize
	if start > total {
		start = total
	}
	end := start + nq.PageSize
	if end > total {
		end = total
	}
	return &model.BookingPage{
		Bookings:   matched[start:end],
		Total:      total,
		Page:       page,
		PageSize:   nq.PageSize,
		TotalPages: totalPages,
	}, nil
}

func (s *Store) GetBookingByID(id int64) (*model.Booking, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	doc, found, err := s.client.getDoc(ctx, s.col("bookings"), strconv.FormatInt(id, 10))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, model.ErrNotFound
	}
	rec, err := decodeRecord[bookingRecord](doc)
	if err != nil {
		return nil, err
	}
	if rec.DeletedAt != "" {
		return nil, model.ErrNotFound
	}
	if rec.Activities == nil {
		rec.Activities = []model.BookingActivity{}
	}
	summarizeBookingNotes(&rec.Booking)
	return &rec.Booking, nil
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

	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := s.client.ctx()
	defer cancel()

	doc, found, err := s.client.getDoc(ctx, s.col("bookings"), strconv.FormatInt(id, 10))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, model.ErrNotFound
	}
	rec, err := decodeRecord[bookingRecord](doc)
	if err != nil {
		return nil, err
	}
	if rec.DeletedAt != "" {
		return nil, model.ErrNotFound
	}

	prevStatus := rec.Status
	if cleanStatus == "" {
		cleanStatus = prevStatus
	}
	if !model.ValidBookingStatuses[cleanStatus] {
		return nil, errors.New("Status must be pending, confirmed, completed, or cancelled.")
	}

	statusChanged := cleanStatus != prevStatus
	if statusChanged {
		rec.Status = cleanStatus
	}
	if statusChanged || cleanNote != "" {
		actID, err := s.nextCounterLocked(ctx, "activity")
		if err != nil {
			return nil, err
		}
		recPrev, recNew := "", ""
		if statusChanged {
			recPrev = prevStatus
			recNew = cleanStatus
		}
		act := model.BookingActivity{
			ID:             actID,
			BookingID:      id,
			Author:         cleanAuthor,
			PreviousStatus: recPrev,
			NewStatus:      recNew,
			Note:           cleanNote,
			CreatedAt:      store.NowISO(),
		}
		rec.Activities = append([]model.BookingActivity{act}, rec.Activities...)
	}
	if rec.Activities == nil {
		rec.Activities = []model.BookingActivity{}
	}
	summarizeBookingNotes(&rec.Booking)
	if err := s.saveBookingRecord(ctx, *rec); err != nil {
		return nil, err
	}
	return &rec.Booking, nil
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

	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := s.client.ctx()
	defer cancel()

	doc, found, err := s.client.getDoc(ctx, s.col("bookings"), strconv.FormatInt(id, 10))
	if err != nil {
		return err
	}
	if !found {
		return model.ErrNotFound
	}
	rec, err := decodeRecord[bookingRecord](doc)
	if err != nil {
		return err
	}
	if rec.DeletedAt != "" {
		return model.ErrNotFound
	}
	rec.DeletedAt = store.NowISO()
	rec.DeletedBy = cleanBy
	return s.saveBookingRecord(ctx, *rec)
}

func (s *Store) GetDashboardStats() (*model.DashboardStats, error) {
	ctx, cancel := s.client.ctx()
	defer cancel()

	bookingRecs, err := s.listBookingRecords(ctx, false)
	if err != nil {
		return nil, err
	}
	bookings := make([]model.Booking, len(bookingRecs))
	for i, r := range bookingRecs {
		bookings[i] = r.Booking
	}
	pkgs, err := s.ListPackages(true)
	if err != nil {
		return nil, err
	}
	return store.ComputeDashboardStats(bookings, len(pkgs), time.Now().UTC()), nil
}
