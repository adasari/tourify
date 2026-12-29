package whatsapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"boat-tourism/internal/model"
)

type recordingSender struct {
	mu       sync.Mutex
	messages []Message
	sendErr  error
}

func (r *recordingSender) Send(_ context.Context, msg Message) error {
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
		Phone:   "+91 98765 43210",
		Address: "Pattiseema Village Jetty",
	}
}

func sampleBooking() model.Booking {
	return model.Booking{
		ID:            7,
		Reference:     "RR-20261215-XY90",
		CustomerName:  "Ravi Teja",
		CustomerPhone: "+91 99887 76655",
		CustomerEmail: "ravi@example.com",
		PackageID:     "papikondalu-day",
		PackageName:   "Papikondalu Day Cruise",
		TravelDate:    "2026-12-15",
		Guests:        4,
		Notes:         "Near upper deck",
		Status:        "pending",
	}
}

func TestMetaCloudSenderTextTemplateAndErrorHandling(t *testing.T) {
	var gotAuth, gotPath string
	var gotPayload map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotPayload)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.123"}]}`))
	}))
	defer srv.Close()

	sender := &MetaCloudSender{
		AccessToken:   "EAAG-secret-token",
		PhoneNumberID: "10987654321",
		APIVersion:    "v21.0",
		BaseURL:       srv.URL,
		Client:        srv.Client(),
	}

	// Plain text message
	if err := sender.Send(context.Background(), Message{
		To:   "+91 98765 43210",
		Body: "*New Booking*\nRef: RR-123",
	}); err != nil {
		t.Fatalf("MetaCloudSender text Send: %v", err)
	}
	if gotAuth != "Bearer EAAG-secret-token" || gotPath != "/v21.0/10987654321/messages" {
		t.Fatalf("unexpected auth/path: auth=%q path=%q", gotAuth, gotPath)
	}
	if gotPayload["to"] != "919876543210" || gotPayload["type"] != "text" {
		t.Fatalf("unexpected text payload: %+v", gotPayload)
	}

	// Template message (for proactive customer updates outside 24h window)
	if err := sender.Send(context.Background(), Message{
		To:             "+91 99887 76655",
		TemplateName:   "booking_update",
		TemplateLang:   "en",
		TemplateParams: []string{"Ravi Teja", "RR-123", "Day Cruise", "2026-12-15", "Confirmed"},
	}); err != nil {
		t.Fatalf("MetaCloudSender template Send: %v", err)
	}
	if gotPayload["type"] != "template" {
		t.Fatalf("expected template payload, got %+v", gotPayload)
	}

	// API error never leaks access token
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"Invalid OAuth access token","code":190}}`))
	}))
	defer errSrv.Close()

	sender.BaseURL = errSrv.URL
	err := sender.Send(context.Background(), Message{To: "+919876543210", Body: "hi"})
	if err == nil || !strings.Contains(err.Error(), "Invalid OAuth access token") || strings.Contains(err.Error(), "EAAG-secret-token") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTwilioSenderSuccessAndErrorHandling(t *testing.T) {
	var gotUser, gotPass, gotPath string
	var gotForm url.Values

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPass, _ = r.BasicAuth()
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		gotForm, _ = url.ParseQuery(string(raw))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"sid":"SM123"}`))
	}))
	defer srv.Close()

	sender := &TwilioSender{
		AccountSID: "AC9999999999",
		AuthToken:  "twilio-secret-auth-token",
		From:       "whatsapp:+14155238886",
		BaseURL:    srv.URL,
		Client:     srv.Client(),
	}

	if err := sender.Send(context.Background(), Message{
		To:   "+91 98765 43210",
		Body: "*Booking Confirmed*\nRef: RR-123",
	}); err != nil {
		t.Fatalf("TwilioSender.Send: %v", err)
	}
	if gotUser != "AC9999999999" || gotPass != "twilio-secret-auth-token" || gotPath != "/2010-04-01/Accounts/AC9999999999/Messages.json" {
		t.Fatalf("unexpected auth/path: user=%q path=%q", gotUser, gotPath)
	}
	if gotForm.Get("From") != "whatsapp:+14155238886" || gotForm.Get("To") != "whatsapp:+919876543210" {
		t.Fatalf("unexpected form fields: %+v", gotForm)
	}

	// API error never leaks auth token
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":20003,"message":"Authentication Error"}`))
	}))
	defer errSrv.Close()

	sender.BaseURL = errSrv.URL
	err := sender.Send(context.Background(), Message{To: "+919876543210", Body: "hi"})
	if err == nil || !strings.Contains(err.Error(), "Authentication Error") || strings.Contains(err.Error(), "twilio-secret-auth-token") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAsyncNotifierLifecycleAndTemplateDispatch(t *testing.T) {
	rec := &recordingSender{}
	notifier := NewNotifierWithSender(Config{
		Enabled:           true,
		Provider:          ProviderMeta,
		MetaAccessToken:   "EAAG-never-leak",
		MetaPhoneNumberID: "100200300",
		To:                "+91 98765 43210",
		NotifyCustomer:    true,
		CustomerTemplate:  "boat_booking_update",
		TemplateLanguage:  "en",
		Timeout:           5 * time.Second,
	}, rec)
	business := sampleBusiness()
	booking := sampleBooking()

	// Status never exposes access token
	st := notifier.Status(business)
	if !st.Enabled || !st.Configured || !st.CredentialsReady || st.Provider != ProviderMeta {
		t.Fatalf("unexpected status: %+v", st)
	}
	rawStatus, _ := json.Marshal(st)
	if strings.Contains(string(rawStatus), "EAAG-never-leak") {
		t.Fatalf("status leaked secret token: %s", string(rawStatus))
	}

	// 1. Booking created -> owner (text) + customer (template)
	notifier.NotifyBookingCreated(business, booking)

	// 2. Unchanged status -> skipped
	notifier.NotifyBookingStatusUpdated(business, booking, "pending")

	// 3. pending -> confirmed -> owner + customer
	confirmed := booking
	confirmed.Status = "confirmed"
	notifier.NotifyBookingStatusUpdated(business, confirmed, "pending")

	// 4. Delete pending booking -> owner + customer
	notifier.NotifyBookingDeleted(business, booking)

	// 5. Delete completed booking -> owner ONLY
	completed := booking
	completed.Status = "completed"
	notifier.NotifyBookingDeleted(business, completed)

	// 6. Sync test message
	recipient, err := notifier.SendTestMessage(context.Background(), business, "")
	if err != nil || recipient != "+919876543210" {
		t.Fatalf("SendTestMessage: recipient=%q err=%v", recipient, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := notifier.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}

	msgs := rec.Messages()
	// created (2) + confirmed (2) + deleted-pending (2) + deleted-completed (1) + test (1) = 8
	if len(msgs) != 8 {
		t.Fatalf("expected 8 WhatsApp messages, got %d", len(msgs))
	}
	var ownerCount, customerCount, customerTemplated int
	for _, m := range msgs {
		if m.To == "919876543210" {
			ownerCount++
		} else if m.To == "919988776655" {
			customerCount++
			if m.TemplateName == "boat_booking_update" && len(m.TemplateParams) == 5 {
				customerTemplated++
			}
		}
	}
	if ownerCount != 5 || customerCount != 3 || customerTemplated != 3 {
		t.Fatalf("unexpected distribution: owner=%d customer=%d templated=%d", ownerCount, customerCount, customerTemplated)
	}
}

func TestAsyncNotifierFallbackToBusinessPhoneAndOwnerOnly(t *testing.T) {
	rec := &recordingSender{}
	notifier := NewNotifierWithSender(Config{
		Enabled:          true,
		Provider:         ProviderTwilio,
		TwilioAccountSID: "AC123",
		TwilioAuthToken:  "tok",
		TwilioFrom:       "+14155238886",
		NotifyCustomer:   false,
	}, rec)
	business := sampleBusiness()

	st := notifier.Status(business)
	if !st.Configured || len(st.Recipients) != 1 || st.Recipients[0] != "+919876543210" {
		t.Fatalf("expected fallback to business.Phone, got %+v", st)
	}

	notifier.NotifyBookingCreated(business, sampleBooking())
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = notifier.Close(ctx)

	msgs := rec.Messages()
	if len(msgs) != 1 || msgs[0].To != "919876543210" {
		t.Fatalf("expected 1 owner-only WhatsApp message, got %+v", msgs)
	}

	// Disabled notifier rejects SendTestMessage cleanly
	disabled := NewNotifier(Config{Enabled: false, Provider: ProviderMeta})
	if _, err := disabled.SendTestMessage(context.Background(), business, "+919876543210"); err == nil {
		t.Fatalf("expected error when disabled")
	}
}
