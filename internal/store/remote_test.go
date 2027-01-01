package store

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"boat-tourism/internal/model"
)

type mockHranaValue struct {
	Type   string  `json:"type"`
	Value  any     `json:"value,omitempty"`
	Base64 *string `json:"base64,omitempty"`
}

type mockHranaPipelineReq struct {
	Baton    string `json:"baton,omitempty"`
	Requests []struct {
		Type string `json:"type"`
		Stmt *struct {
			SQL      string           `json:"sql"`
			Args     []mockHranaValue `json:"args"`
			WantRows bool             `json:"want_rows"`
		} `json:"stmt,omitempty"`
	} `json:"requests"`
}

func startMockTursoServer(t *testing.T, expectedToken string) *httptest.Server {
	t.Helper()
	backingPath := filepath.Join(t.TempDir(), "remote-backing.sqlite")
	backingDB, err := sql.Open("sqlite", backingPath)
	if err != nil {
		t.Fatalf("open backing sqlite: %v", err)
	}
	backingDB.SetMaxOpenConns(1)
	backingDB.SetMaxIdleConns(1)
	t.Cleanup(func() { _ = backingDB.Close() })

	var mu sync.Mutex

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/pipeline" {
			http.NotFound(w, r)
			return
		}
		if expectedToken != "" && r.Header.Get("Authorization") != "Bearer "+expectedToken {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid bearer token"})
			return
		}

		var req mockHranaPipelineReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		mu.Lock()
		defer mu.Unlock()

		results := make([]map[string]any, 0, len(req.Requests))
		baton := "mock-baton-1"
		for _, item := range req.Requests {
			switch item.Type {
			case "close":
				baton = ""
				results = append(results, map[string]any{
					"type":     "ok",
					"response": map[string]any{"type": "close"},
				})
			case "execute":
				if item.Stmt == nil {
					continue
				}
				args := make([]any, 0, len(item.Stmt.Args))
				for _, a := range item.Stmt.Args {
					switch a.Type {
					case "null":
						args = append(args, nil)
					case "integer":
						s, _ := a.Value.(string)
						n, _ := strconv.ParseInt(s, 10, 64)
						args = append(args, n)
					case "float":
						args = append(args, a.Value)
					case "blob":
						if a.Base64 != nil {
							b, _ := base64.StdEncoding.WithPadding(base64.NoPadding).DecodeString(*a.Base64)
							args = append(args, b)
						} else {
							args = append(args, nil)
						}
					default:
						args = append(args, a.Value)
					}
				}

				if item.Stmt.WantRows {
					rows, err := backingDB.Query(item.Stmt.SQL, args...)
					if err != nil {
						results = append(results, map[string]any{
							"type":  "error",
							"error": map[string]any{"message": err.Error()},
						})
						continue
					}
					cols, _ := rows.Columns()
					colTypes, _ := rows.ColumnTypes()
					hranaCols := make([]map[string]any, len(cols))
					for i, name := range cols {
						decl := ""
						if i < len(colTypes) {
							decl = colTypes[i].DatabaseTypeName()
						}
						hranaCols[i] = map[string]any{"name": name, "decltype": decl}
					}
					hranaRows := make([][]mockHranaValue, 0)
					for rows.Next() {
						dest := make([]any, len(cols))
						ptrs := make([]any, len(cols))
						for i := range dest {
							ptrs[i] = &dest[i]
						}
						if err := rows.Scan(ptrs...); err != nil {
							rows.Close()
							results = append(results, map[string]any{
								"type":  "error",
								"error": map[string]any{"message": err.Error()},
							})
							break
						}
						rowVals := make([]mockHranaValue, len(cols))
						for i, v := range dest {
							switch tv := v.(type) {
							case nil:
								rowVals[i] = mockHranaValue{Type: "null"}
							case int64:
								rowVals[i] = mockHranaValue{Type: "integer", Value: strconv.FormatInt(tv, 10)}
							case float64:
								rowVals[i] = mockHranaValue{Type: "float", Value: tv}
							case []byte:
								rowVals[i] = mockHranaValue{Type: "text", Value: string(tv)}
							case string:
								rowVals[i] = mockHranaValue{Type: "text", Value: tv}
							default:
								rowVals[i] = mockHranaValue{Type: "text", Value: ""}
							}
						}
						hranaRows = append(hranaRows, rowVals)
					}
					_ = rows.Close()
					results = append(results, map[string]any{
						"type": "ok",
						"response": map[string]any{
							"type": "execute",
							"result": map[string]any{
								"cols":               hranaCols,
								"rows":               hranaRows,
								"affected_row_count": 0,
							},
						},
					})
				} else {
					res, err := backingDB.Exec(item.Stmt.SQL, args...)
					if err != nil {
						results = append(results, map[string]any{
							"type":  "error",
							"error": map[string]any{"message": err.Error()},
						})
						continue
					}
					affected, _ := res.RowsAffected()
					lastID, _ := res.LastInsertId()
					lastIDStr := strconv.FormatInt(lastID, 10)
					results = append(results, map[string]any{
						"type": "ok",
						"response": map[string]any{
							"type": "execute",
							"result": map[string]any{
								"cols":               []any{},
								"rows":               []any{},
								"affected_row_count": affected,
								"last_insert_rowid":  lastIDStr,
							},
						},
					})
				}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"baton":   baton,
			"results": results,
		})
	}))
}

func TestOpenRemoteTursoStoreEndToEnd(t *testing.T) {
	const expectedToken = "test-decrypted-turso-bearer-token"
	srv := startMockTursoServer(t, expectedToken)
	defer srv.Close()

	seedPath := filepath.Join("..", "..", "site-config.json")

	// Wrong token must fail cleanly without leaking the token
	_, err := OpenWithOptions(Options{
		Driver:         DriverTurso,
		DatabaseURL:    srv.URL,
		AuthToken:      "wrong-secret-token-value",
		SeedConfigPath: seedPath,
	})
	if err == nil {
		t.Fatalf("expected auth error with wrong remote token")
	}
	if strings.Contains(err.Error(), "wrong-secret-token-value") {
		t.Fatalf("error message must not leak auth token: %v", err)
	}

	// Valid token runs full migrate, seed, admin auth, transactional booking update, pagination, and soft delete
	st, err := OpenWithOptions(Options{
		Driver:         DriverTurso,
		DatabaseURL:    srv.URL,
		AuthToken:      expectedToken,
		SeedConfigPath: seedPath,
	})
	if err != nil {
		t.Fatalf("OpenWithOptions remote turso: %v", err)
	}
	defer st.Close()

	if !st.remote {
		t.Fatalf("expected remote flag to be true")
	}

	cfg, err := st.GetPublicSiteConfig()
	if err != nil {
		t.Fatalf("GetPublicSiteConfig remote: %v", err)
	}
	if cfg.Business.Name == "" || len(cfg.Packages) == 0 || len(cfg.Photos) == 0 {
		t.Fatalf("expected remote Turso DB to be seeded from site-config.json")
	}

	adminUser, _, err := st.EnsureAdminUser("admin", "RemotePass123!", true)
	if err != nil || adminUser != "admin" {
		t.Fatalf("EnsureAdminUser remote: user=%q err=%v", adminUser, err)
	}
	u, err := st.AuthenticateAdmin("admin", "RemotePass123!")
	if err != nil || u == nil {
		t.Fatalf("AuthenticateAdmin remote: %v", err)
	}

	created, err := st.CreateBooking(model.BookingInput{
		CustomerName:  "Sita Devi",
		CustomerPhone: "+91 98765 01234",
		CustomerEmail: "sita@example.com",
		PackageID:     cfg.Packages[0].ID,
		TravelDate:    "2026-09-20",
		Guests:        3,
		Notes:         "Window seats",
	})
	if err != nil || created.ID <= 0 {
		t.Fatalf("CreateBooking remote: booking=%+v err=%v", created, err)
	}

	updated, err := st.UpdateBooking(created.ID, "confirmed", "Called customer and confirmed boat", "admin")
	if err != nil || updated.Status != "confirmed" || len(updated.Activities) != 1 {
		t.Fatalf("UpdateBooking remote: booking=%+v err=%v", updated, err)
	}

	page, err := st.ListBookingsPage(model.BookingQuery{Range: "all", Page: 1, PageSize: 10})
	if err != nil || page.Total != 1 || len(page.Bookings) != 1 {
		t.Fatalf("ListBookingsPage remote: page=%+v err=%v", page, err)
	}

	if err := st.DeleteBooking(created.ID, "admin"); err != nil {
		t.Fatalf("DeleteBooking remote: %v", err)
	}

	stats, err := st.GetDashboardStats()
	if err != nil || stats.TotalBookings != 0 {
		t.Fatalf("GetDashboardStats after soft delete remote: stats=%+v err=%v", stats, err)
	}
}
