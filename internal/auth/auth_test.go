package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPasswordHashing(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatalf("expected error for short password")
	}
	hash, err := HashPassword("S3cureBoatPass!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword("S3cureBoatPass!", hash) {
		t.Fatalf("expected VerifyPassword to succeed")
	}
	if VerifyPassword("WrongPass123!", hash) {
		t.Fatalf("expected VerifyPassword to reject wrong password")
	}
}

func TestSessionTokenAndHash(t *testing.T) {
	t1, err := GenerateToken(32)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	t2, err := GenerateToken(32)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	if t1 == t2 || len(t1) < 32 {
		t.Fatalf("expected unique long random tokens")
	}
	if HashSessionToken(t1) != HashSessionToken(t1) || HashSessionToken(t1) == HashSessionToken(t2) {
		t.Fatalf("unexpected token hashing behavior")
	}
}

func TestIsSameOrigin(t *testing.T) {
	getReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/site", nil)
	if !IsSameOrigin(getReq) {
		t.Errorf("GET should be allowed")
	}

	okOrigin := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/bookings", nil)
	okOrigin.Host = "localhost:8080"
	okOrigin.Header.Set("Origin", "http://localhost:8080")
	if !IsSameOrigin(okOrigin) {
		t.Errorf("matching Origin should be allowed")
	}

	badOrigin := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/bookings", nil)
	badOrigin.Host = "localhost:8080"
	badOrigin.Header.Set("Origin", "https://evil.example")
	if IsSameOrigin(badOrigin) {
		t.Errorf("mismatched Origin should be rejected")
	}

	okRef := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/bookings", nil)
	okRef.Host = "localhost:8080"
	okRef.Header.Set("Referer", "http://localhost:8080/admin")
	if !IsSameOrigin(okRef) {
		t.Errorf("matching Referer should be allowed")
	}

	badRef := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/bookings", nil)
	badRef.Host = "localhost:8080"
	badRef.Header.Set("Referer", "https://evil.example/phish")
	if IsSameOrigin(badRef) {
		t.Errorf("mismatched Referer should be rejected")
	}
}

func TestSlidingRateLimiter(t *testing.T) {
	rl := NewSlidingRateLimiter(2, 40*time.Millisecond)
	if ok, _ := rl.Check("1.2.3.4"); !ok {
		t.Fatalf("first check should be allowed")
	}
	rl.Record("1.2.3.4")
	if ok, _ := rl.Check("1.2.3.4"); !ok {
		t.Fatalf("second check should be allowed")
	}
	rl.Record("1.2.3.4")
	if ok, retry := rl.Check("1.2.3.4"); ok || retry < 1 {
		t.Fatalf("third request within window should be blocked, got ok=%v retry=%d", ok, retry)
	}
	if ok, _ := rl.Check("5.6.7.8"); !ok {
		t.Fatalf("different key should be allowed")
	}
	time.Sleep(50 * time.Millisecond)
	if ok, _ := rl.Check("1.2.3.4"); !ok {
		t.Fatalf("request after window expiry should be allowed")
	}
}
