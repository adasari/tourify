package email

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"boat-tourism/internal/model"
)

type recordingSender struct {
	mu       sync.Mutex
	messages []Message
	sendErr  error
	delay    time.Duration
}

func (r *recordingSender) Send(ctx context.Context, msg Message) error {
	if r.delay > 0 {
		select {
		case <-time.After(r.delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sendErr != nil {
		return r.sendErr
	}
	r.messages = append(r.messages, msg)
	return nil
}

func (r *recordingSender) Messages() []Message {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Message, len(r.messages))
	copy(out, r.messages)
	return out
}

func sampleBusiness() model.Business {
	return model.Business{
		Name:    "River & Reed",
		Village: "Pattiseema",
		Region:  "Godavari",
		Phone:   "+91 98765 43210",
		Email:   "desk@riverandreed.example",
		Hours:   "6:00 AM - 6:30 PM",
		Address: "Village Jetty, Pattiseema",
	}
}

func sampleBooking() model.Booking {
	return model.Booking{
		ID:            42,
		Reference:     "RR-20260901-AB12",
		CustomerName:  "Ananya Rao",
		CustomerPhone: "+91 99887 76655",
		CustomerEmail: "ananya@example.com",
		PackageID:     "papikondalu-day",
		PackageName:   "Papikondalu Day Cruise",
		TravelDate:    "2026-09-01",
		Guests:        4,
		Notes:         "Window seats if available",
		Status:        "pending",
		CreatedAt:     "2026-08-20T10:00:00Z",
	}
}

func TestBrevoSenderSuccessAndAPIError(t *testing.T) {
	var gotKey string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("api-key")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"messageId":"<123@brevo>"}`))
	}))
	defer srv.Close()

	sender := &BrevoSender{
		APIKey:   "xkeysib-secret-token",
		Endpoint: srv.URL,
		Client:   srv.Client(),
	}
	err := sender.Send(context.Background(), Message{
		FromName: "River & Reed",
		FromAddr: "sender@gmail.com",
		To:       []string{"owner@gmail.com", "OWNER@gmail.com"},
		ReplyTo:  "guest@example.com",
		Subject:  "New Booking\r\nBcc: evil@attacker.com",
		TextBody: "Hello plain",
		HTMLBody: "<p>Hello html</p>",
	})
	if err != nil {
		t.Fatalf("BrevoSender.Send: %v", err)
	}
	if gotKey != "xkeysib-secret-token" {
		t.Fatalf("expected api-key header, got %q", gotKey)
	}
	if strings.Contains(gotBody["subject"].(string), "\r") || strings.Contains(gotBody["subject"].(string), "\n") {
		t.Fatalf("subject header was not sanitized: %q", gotBody["subject"])
	}
	toList := gotBody["to"].([]any)
	if len(toList) != 1 {
		t.Fatalf("expected deduplicated single recipient, got %v", toList)
	}

	// API failure returns parsed error without leaking API key
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"unauthorized","message":"Key not found"}`))
	}))
	defer errSrv.Close()

	sender.Endpoint = errSrv.URL
	err = sender.Send(context.Background(), Message{
		FromAddr: "sender@gmail.com",
		To:       []string{"owner@gmail.com"},
		Subject:  "Test",
		TextBody: "Body",
	})
	if err == nil || !strings.Contains(err.Error(), "Key not found") || strings.Contains(err.Error(), "xkeysib-secret-token") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResendSenderSuccessAndHeaderAuth(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"re_123"}`))
	}))
	defer srv.Close()

	sender := &ResendSender{
		APIKey:   "re_test_apikey",
		Endpoint: srv.URL,
		Client:   srv.Client(),
	}
	err := sender.Send(context.Background(), Message{
		FromName: "River & Reed",
		FromAddr: "bookings@riverandreed.example",
		To:       []string{"owner@gmail.com"},
		ReplyTo:  "guest@example.com",
		Subject:  "Booking Confirmed",
		TextBody: "Confirmed",
		HTMLBody: "<p>Confirmed</p>",
	})
	if err != nil {
		t.Fatalf("ResendSender.Send: %v", err)
	}
	if gotAuth != "Bearer re_test_apikey" {
		t.Fatalf("expected Bearer auth header, got %q", gotAuth)
	}
	if gotBody["reply_to"] != "guest@example.com" {
		t.Fatalf("expected reply_to, got %v", gotBody["reply_to"])
	}
	if !strings.Contains(gotBody["from"].(string), "bookings@riverandreed.example") {
		t.Fatalf("unexpected from: %v", gotBody["from"])
	}
}

func TestGmailAPISenderTokenCacheRefreshAndMIME(t *testing.T) {
	var tokenCalls atomic.Int32
	var sendCalls atomic.Int32
	var lastRawMIME string

	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := tokenCalls.Add(1)
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "refresh-secret" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		tok := "access-token-1"
		if n > 1 {
			tok = "access-token-2"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": tok,
			"expires_in":   3600,
		})
	}))
	defer tokenSrv.Close()

	sendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callNum := sendCalls.Add(1)
		// Force a 401 on the 3rd send call to verify automatic token refresh retry
		if callNum == 3 && r.Header.Get("Authorization") == "Bearer access-token-1" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid Credentials"}}`))
			return
		}
		var body struct {
			Raw string `json:"raw"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		decoded, err := base64.RawURLEncoding.DecodeString(body.Raw)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		lastRawMIME = string(decoded)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"msg-1"}`))
	}))
	defer sendSrv.Close()

	sender := &GmailAPISender{
		ClientID:      "client-id",
		ClientSecret:  "client-secret",
		RefreshToken:  "refresh-secret",
		TokenEndpoint: tokenSrv.URL,
		SendEndpoint:  sendSrv.URL,
		Client:        sendSrv.Client(),
	}

	msg := Message{
		FromName: "River & Reed",
		FromAddr: "village@gmail.com",
		To:       []string{"owner@gmail.com"},
		ReplyTo:  "guest@example.com",
		Subject:  "Booking ₹1,200 Confirmed",
		TextBody: "Confirmed ₹1,200",
		HTMLBody: "<p>Confirmed ₹1,200</p>",
	}

	// Send #1: exchanges refresh token
	if err := sender.Send(context.Background(), msg); err != nil {
		t.Fatalf("send #1: %v", err)
	}
	// Send #2: reuses cached access token
	if err := sender.Send(context.Background(), msg); err != nil {
		t.Fatalf("send #2: %v", err)
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("expected cached token reuse (1 token call), got %d", tokenCalls.Load())
	}

	// Send #3: server returns 401 -> refreshes token and succeeds on retry
	if err := sender.Send(context.Background(), msg); err != nil {
		t.Fatalf("send #3 after 401 retry: %v", err)
	}
	if tokenCalls.Load() != 2 {
		t.Fatalf("expected token refresh on 401 (2 token calls), got %d", tokenCalls.Load())
	}
	if !strings.Contains(lastRawMIME, "Content-Type: multipart/alternative") ||
		!strings.Contains(lastRawMIME, "To: owner@gmail.com") ||
		!strings.Contains(lastRawMIME, "Reply-To: guest@example.com") {
		t.Fatalf("unexpected MIME output:\n%s", lastRawMIME)
	}
}

func TestTemplatesEscapeHTMLInjection(t *testing.T) {
	b := sampleBusiness()
	booking := sampleBooking()
	booking.CustomerName = `<script>alert("xss")</script>`
	booking.Notes = `<img src=x onerror=alert(1)>`

	msg := buildOwnerBookingCreatedEmail(b, booking, "sender@gmail.com", []string{"owner@gmail.com"})
	if strings.Contains(msg.HTMLBody, "<script>") || strings.Contains(msg.HTMLBody, "<img src=x") {
		t.Fatalf("HTML email did not escape untrusted user input: %s", msg.HTMLBody)
	}
	if !strings.Contains(msg.HTMLBody, "&lt;script&gt;") {
		t.Fatalf("expected escaped script tag in HTML body")
	}
}

func TestAsyncNotifierEventsAndLifecycle(t *testing.T) {
	rec := &recordingSender{}
	cfg := Config{
		Enabled:        true,
		Provider:       ProviderBrevo,
		APIKey:         "test-api-key",
		From:           "noreply@riverandreed.example",
		To:             "owner@gmail.com",
		NotifyCustomer: true,
		Timeout:        5 * time.Second,
	}
	notifier := NewNotifierWithSender(cfg, rec)
	business := sampleBusiness()
	booking := sampleBooking()

	// 1. Status check: ready & never leaks secrets
	st := notifier.Status(business)
	if !st.Enabled || !st.Configured || !st.CredentialsReady || st.Provider != ProviderBrevo {
		t.Fatalf("unexpected status: %+v", st)
	}
	statusJSON, _ := json.Marshal(st)
	if strings.Contains(string(statusJSON), "test-api-key") {
		t.Fatalf("status JSON leaked secret API key: %s", string(statusJSON))
	}

	// 2. Booking created -> owner + customer
	notifier.NotifyBookingCreated(business, booking)

	// 3. Status unchanged -> no email sent
	notifier.NotifyBookingStatusUpdated(business, booking, "pending")

	// 4. Status changed pending -> confirmed -> owner + customer
	confirmed := booking
	confirmed.Status = "confirmed"
	notifier.NotifyBookingStatusUpdated(business, confirmed, "pending")

	// 5. Booking deleted while pending -> owner + customer cancellation
	notifier.NotifyBookingDeleted(business, booking)

	// 6. Booking deleted while completed -> owner ONLY (no spurious cancellation email to guest)
	completed := booking
	completed.Status = "completed"
	notifier.NotifyBookingDeleted(business, completed)

	// 7. Test email synchronous call
	recipient, err := notifier.SendTestEmail(context.Background(), business, "")
	if err != nil || recipient != "owner@gmail.com" {
		t.Fatalf("SendTestEmail: recipient=%q err=%v", recipient, err)
	}

	// Drain all queued async notifications cleanly
	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := notifier.Close(closeCtx); err != nil {
		t.Fatalf("Close: %v", err)
	}

	msgs := rec.Messages()
	// Expected total:
	// created (2) + confirmed (2) + deleted-pending (2) + deleted-completed (1) + test (1) = 8
	if len(msgs) != 8 {
		t.Fatalf("expected 8 emails, got %d", len(msgs))
	}

	var ownerCount, customerCount int
	var sawTransition, sawConfirmedCust, sawDeletedOwner bool
	for _, m := range msgs {
		if len(m.To) == 1 && m.To[0] == "owner@gmail.com" {
			ownerCount++
			if strings.Contains(m.TextBody, "Pending → Confirmed") {
				sawTransition = true
			}
			if strings.Contains(m.Subject, "Booking Deleted") {
				sawDeletedOwner = true
			}
		} else if len(m.To) == 1 && m.To[0] == "ananya@example.com" {
			customerCount++
			if strings.Contains(m.Subject, "Booking Confirmed") {
				sawConfirmedCust = true
			}
		}
	}
	if ownerCount != 5 || customerCount != 3 {
		t.Fatalf("expected 5 owner emails and 3 customer emails, got owner=%d customer=%d", ownerCount, customerCount)
	}
	if !sawTransition || !sawConfirmedCust || !sawDeletedOwner {
		t.Fatalf("missing expected message content: transition=%v confirmedCust=%v deletedOwner=%v", sawTransition, sawConfirmedCust, sawDeletedOwner)
	}
}

func TestAsyncNotifierOwnerOnlyAndFallbackStatus(t *testing.T) {
	rec := &recordingSender{}
	notifier := NewNotifierWithSender(Config{
		Enabled:        true,
		Provider:       ProviderGmailAPI,
		GmailClientID:  "cid",
		GmailClientSecret: "csec",
		GmailRefreshToken: "rtok",
		NotifyCustomer: false,
	}, rec)
	business := sampleBusiness()

	// EMAIL_TO unset -> falls back to business.Email
	st := notifier.Status(business)
	if !st.Configured || len(st.Recipients) != 1 || st.Recipients[0] != "desk@riverandreed.example" {
		t.Fatalf("expected fallback to business.Email, got %+v", st)
	}

	notifier.NotifyBookingCreated(business, sampleBooking())
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = notifier.Close(ctx)

	msgs := rec.Messages()
	if len(msgs) != 1 || msgs[0].To[0] != "desk@riverandreed.example" {
		t.Fatalf("expected 1 owner-only email, got %+v", msgs)
	}

	// Disabled notifier returns helpful error on SendTestEmail
	disabled := NewNotifier(Config{Enabled: false, Provider: ProviderResend})
	if _, err := disabled.SendTestEmail(context.Background(), business, "owner@gmail.com"); err == nil {
		t.Fatalf("expected error when disabled")
	}
}
