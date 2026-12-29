package whatsapp

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"boat-tourism/internal/model"
	"boat-tourism/internal/notifications"
)

const (
	ChannelID      = "whatsapp"
	ProviderMeta   = "meta"
	ProviderTwilio = "twilio"

	defaultTimeout   = 15 * time.Second
	defaultQueueSize = 64
)

var (
	_ notifications.Channel = (*AsyncNotifier)(nil)
	_ notifications.Channel = (*NoopNotifier)(nil)
)

// Config holds WhatsApp delivery settings. Secret credentials are supplied only from env vars.
type Config struct {
	Enabled           bool
	Provider          string // "meta" or "twilio"
	To                string // Comma-separated owner WhatsApp phone(s); falls back to business.Phone
	NotifyCustomer    bool
	Timeout           time.Duration
	MetaAPIVersion    string
	TemplateLanguage  string
	CustomerTemplate  string
	MetaAccessToken   string
	MetaPhoneNumberID string
	TwilioAccountSID  string
	TwilioAuthToken   string
	TwilioFrom        string
}

// Status is a safe, secret-free summary returned by GET /api/admin/settings and logged on startup.
type Status struct {
	Enabled          bool     `json:"enabled"`
	Configured       bool     `json:"configured"`
	Provider         string   `json:"provider"`
	From             string   `json:"from"`
	Recipients       []string `json:"recipients"`
	NotifyCustomer   bool     `json:"notifyCustomer"`
	AuthMode         string   `json:"authMode"`
	CredentialsReady bool     `json:"credentialsReady"`
	CustomerTemplate string   `json:"customerTemplate,omitempty"`
	Reason           string   `json:"reason,omitempty"`
}

// Notifier dispatches booking lifecycle WhatsApp notifications asynchronously and supports sync test sends.
type Notifier interface {
	Status(business model.Business) Status
	NotifyBookingCreated(business model.Business, booking model.Booking)
	NotifyBookingStatusUpdated(business model.Business, booking model.Booking, previousStatus string)
	NotifyBookingDeleted(business model.Business, booking model.Booking)
	SendTestMessage(ctx context.Context, business model.Business, toOverride string) (string, error)
	Close(ctx context.Context) error
}

type queuedTask struct {
	label string
	msg   Message
}

type AsyncNotifier struct {
	cfg       Config
	sender    Sender
	queue     chan queuedTask
	done      chan struct{}
	closeOnce sync.Once
	mu        sync.RWMutex
	closed    bool
}

// NewNotifier constructs a WhatsApp notifier backed by the configured HTTPS provider.
func NewNotifier(cfg Config) *AsyncNotifier {
	cfg = normalizeConfig(cfg)
	client := &http.Client{Timeout: cfg.Timeout}

	var sender Sender
	switch cfg.Provider {
	case ProviderTwilio:
		sender = &TwilioSender{
			AccountSID: cfg.TwilioAccountSID,
			AuthToken:  cfg.TwilioAuthToken,
			From:       cfg.TwilioFrom,
			Client:     client,
		}
	default:
		sender = &MetaCloudSender{
			AccessToken:   cfg.MetaAccessToken,
			PhoneNumberID: cfg.MetaPhoneNumberID,
			APIVersion:    cfg.MetaAPIVersion,
			Client:        client,
		}
	}
	return NewNotifierWithSender(cfg, sender)
}

// NewNotifierWithSender creates an AsyncNotifier with a custom Sender (used in unit & server tests).
func NewNotifierWithSender(cfg Config, sender Sender) *AsyncNotifier {
	cfg = normalizeConfig(cfg)
	n := &AsyncNotifier{
		cfg:    cfg,
		sender: sender,
		queue:  make(chan queuedTask, defaultQueueSize),
		done:   make(chan struct{}),
	}
	go n.worker()
	return n
}

func normalizeConfig(cfg Config) Config {
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case ProviderTwilio, "twilio_whatsapp", "twilio-whatsapp":
		cfg.Provider = ProviderTwilio
	default:
		cfg.Provider = ProviderMeta
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	if strings.TrimSpace(cfg.MetaAPIVersion) == "" {
		cfg.MetaAPIVersion = defaultMetaVersion
	}
	if strings.TrimSpace(cfg.TemplateLanguage) == "" {
		cfg.TemplateLanguage = "en"
	}
	return cfg
}

func (n *AsyncNotifier) worker() {
	defer close(n.done)
	for task := range n.queue {
		ctx, cancel := context.WithTimeout(context.Background(), n.cfg.Timeout)
		err := n.sender.Send(ctx, task.msg)
		cancel()
		if err != nil {
			log.Printf("WARN: whatsapp notification (%s) failed: %v", task.label, err)
		}
	}
}

func (n *AsyncNotifier) enqueue(label string, msg Message) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.closed {
		return
	}
	select {
	case n.queue <- queuedTask{label: label, msg: msg}:
	default:
		log.Printf("WARN: whatsapp notification queue full; dropping %s", label)
	}
}

func (n *AsyncNotifier) Close(ctx context.Context) error {
	n.closeOnce.Do(func() {
		n.mu.Lock()
		n.closed = true
		close(n.queue)
		n.mu.Unlock()
	})
	select {
	case <-n.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (n *AsyncNotifier) credentialsReady() (bool, string) {
	switch n.cfg.Provider {
	case ProviderTwilio:
		if strings.TrimSpace(n.cfg.TwilioAccountSID) == "" ||
			strings.TrimSpace(n.cfg.TwilioAuthToken) == "" ||
			strings.TrimSpace(n.cfg.TwilioFrom) == "" {
			return false, "Set WHATSAPP_TWILIO_ACCOUNT_SID, WHATSAPP_TWILIO_AUTH_TOKEN, and WHATSAPP_TWILIO_FROM."
		}
		if _, err := NormalizeWhatsAppPhone(n.cfg.TwilioFrom); err != nil {
			return false, "WHATSAPP_TWILIO_FROM must be a valid E.164 phone number (e.g. +14155238886)."
		}
		return true, ""
	default:
		if strings.TrimSpace(n.cfg.MetaAccessToken) == "" || strings.TrimSpace(n.cfg.MetaPhoneNumberID) == "" {
			return false, "Set WHATSAPP_META_ACCESS_TOKEN and WHATSAPP_META_PHONE_NUMBER_ID."
		}
		return true, ""
	}
}

func (n *AsyncNotifier) authModeLabel() string {
	switch n.cfg.Provider {
	case ProviderTwilio:
		return "Twilio Account SID & Auth Token (HTTPS)"
	default:
		return "Meta Bearer access token (HTTPS)"
	}
}

func (n *AsyncNotifier) displayFrom() string {
	switch n.cfg.Provider {
	case ProviderTwilio:
		if digits, err := NormalizeWhatsAppPhone(n.cfg.TwilioFrom); err == nil {
			return FormatDisplayPhone(digits)
		}
		return strings.TrimSpace(n.cfg.TwilioFrom)
	default:
		id := strings.TrimSpace(n.cfg.MetaPhoneNumberID)
		if id == "" {
			return ""
		}
		return "Phone ID " + id
	}
}

func parseOwnerRecipients(configuredTo, fallbackPhone string) []string {
	raw := strings.TrimSpace(configuredTo)
	if raw == "" {
		raw = strings.TrimSpace(fallbackPhone)
	}
	if raw == "" {
		return []string{}
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	})
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		digits, err := NormalizeWhatsAppPhone(p)
		if err != nil {
			continue
		}
		if !seen[digits] {
			seen[digits] = true
			out = append(out, digits)
		}
	}
	return out
}

func (n *AsyncNotifier) Status(business model.Business) Status {
	ownerDigits := parseOwnerRecipients(n.cfg.To, business.Phone)
	displayRecipients := make([]string, 0, len(ownerDigits))
	for _, d := range ownerDigits {
		displayRecipients = append(displayRecipients, FormatDisplayPhone(d))
	}
	credsOK, credsReason := n.credentialsReady()

	st := Status{
		Enabled:          n.cfg.Enabled,
		Provider:         n.cfg.Provider,
		From:             n.displayFrom(),
		Recipients:       displayRecipients,
		NotifyCustomer:   n.cfg.NotifyCustomer,
		AuthMode:         n.authModeLabel(),
		CredentialsReady: credsOK,
		CustomerTemplate: strings.TrimSpace(n.cfg.CustomerTemplate),
	}

	if !n.cfg.Enabled {
		st.Reason = "WhatsApp notifications are disabled. Set notifications.whatsapp.enabled=true in service-config.json or WHATSAPP_ENABLED=true."
		return st
	}
	if !credsOK {
		st.Reason = credsReason
		return st
	}
	if len(ownerDigits) == 0 {
		st.Reason = "Set WHATSAPP_TO or configure Primary phone number in Settings."
		return st
	}
	st.Configured = true
	return st
}

func formatWhatsAppProviderLabel(provider string) string {
	switch provider {
	case ProviderTwilio:
		return "Twilio WhatsApp API"
	default:
		return "Meta WhatsApp Cloud API"
	}
}

func whatsappStatusToChannelStatus(st Status) notifications.ChannelStatus {
	customerMode := "Owner alerts only"
	if st.NotifyCustomer {
		if st.CustomerTemplate != "" && st.Provider == ProviderMeta {
			customerMode = "Enabled (template: " + st.CustomerTemplate + ")"
		} else {
			customerMode = "Enabled (sent to guest phone)"
		}
	}
	return notifications.ChannelStatus{
		ID:               ChannelID,
		Name:             "WhatsApp",
		Description:      "Sends owner & guest WhatsApp alerts for new bookings, status updates, and cancellations via Meta Cloud API or Twilio WhatsApp API.",
		Enabled:          st.Enabled,
		Configured:       st.Configured,
		Provider:         st.Provider,
		ProviderLabel:    formatWhatsAppProviderLabel(st.Provider),
		From:             st.From,
		Recipients:       st.Recipients,
		NotifyCustomer:   st.NotifyCustomer,
		CustomerMode:     customerMode,
		AuthMode:         st.AuthMode,
		CredentialsReady: st.CredentialsReady,
		CanSendTest:      st.Enabled && st.CredentialsReady,
		TestInputType:    "tel",
		TestPlaceholder:  "Leave blank for owner phone, or enter e.g. +91 1234567890",
		TestButtonLabel:  "Send test WhatsApp",
		ConfigHint:       "Configure via service-config.json (notifications.whatsapp) and env vars: WHATSAPP_ENABLED, WHATSAPP_PROVIDER (meta|twilio), and Meta/Twilio API credentials.",
		CustomerTemplate: st.CustomerTemplate,
		Reason:           st.Reason,
	}
}

func (*AsyncNotifier) ID() string   { return ChannelID }
func (*AsyncNotifier) Name() string { return "WhatsApp" }

func (n *AsyncNotifier) ChannelStatus(business model.Business) notifications.ChannelStatus {
	return whatsappStatusToChannelStatus(n.Status(business))
}

func (n *AsyncNotifier) SendTest(ctx context.Context, business model.Business, toOverride string) (string, error) {
	return n.SendTestMessage(ctx, business, toOverride)
}

func (n *AsyncNotifier) activeCustomerTemplate() (string, string) {
	if n.cfg.Provider != ProviderMeta {
		return "", ""
	}
	return strings.TrimSpace(n.cfg.CustomerTemplate), n.cfg.TemplateLanguage
}

func (n *AsyncNotifier) NotifyBookingCreated(business model.Business, booking model.Booking) {
	st := n.Status(business)
	if !st.Enabled || !st.CredentialsReady {
		return
	}
	for _, ownerDigits := range parseOwnerRecipients(n.cfg.To, business.Phone) {
		n.enqueue("owner:booking_created:"+booking.Reference,
			buildOwnerBookingCreatedMessage(business, booking, ownerDigits))
	}
	if n.cfg.NotifyCustomer {
		if custDigits, err := NormalizeWhatsAppPhone(booking.CustomerPhone); err == nil {
			tmpl, lang := n.activeCustomerTemplate()
			n.enqueue("customer:booking_created:"+booking.Reference,
				buildCustomerBookingCreatedMessage(business, booking, custDigits, tmpl, lang))
		}
	}
}

func (n *AsyncNotifier) NotifyBookingStatusUpdated(business model.Business, booking model.Booking, previousStatus string) {
	if strings.EqualFold(strings.TrimSpace(previousStatus), strings.TrimSpace(booking.Status)) {
		return
	}
	st := n.Status(business)
	if !st.Enabled || !st.CredentialsReady {
		return
	}
	for _, ownerDigits := range parseOwnerRecipients(n.cfg.To, business.Phone) {
		n.enqueue("owner:booking_status:"+booking.Reference,
			buildOwnerStatusUpdatedMessage(business, booking, previousStatus, ownerDigits))
	}
	if n.cfg.NotifyCustomer {
		if custDigits, err := NormalizeWhatsAppPhone(booking.CustomerPhone); err == nil {
			tmpl, lang := n.activeCustomerTemplate()
			n.enqueue("customer:booking_status:"+booking.Reference,
				buildCustomerStatusUpdatedMessage(business, booking, custDigits, tmpl, lang))
		}
	}
}

func (n *AsyncNotifier) NotifyBookingDeleted(business model.Business, booking model.Booking) {
	st := n.Status(business)
	if !st.Enabled || !st.CredentialsReady {
		return
	}
	for _, ownerDigits := range parseOwnerRecipients(n.cfg.To, business.Phone) {
		n.enqueue("owner:booking_deleted:"+booking.Reference,
			buildOwnerBookingDeletedMessage(business, booking, ownerDigits))
	}
	// Only notify customer if the deleted booking was still active (pending or confirmed).
	status := strings.ToLower(strings.TrimSpace(booking.Status))
	if n.cfg.NotifyCustomer && (status == "pending" || status == "confirmed") {
		if custDigits, err := NormalizeWhatsAppPhone(booking.CustomerPhone); err == nil {
			tmpl, lang := n.activeCustomerTemplate()
			n.enqueue("customer:booking_deleted:"+booking.Reference,
				buildCustomerBookingDeletedMessage(business, booking, custDigits, tmpl, lang))
		}
	}
}

func (n *AsyncNotifier) SendTestMessage(ctx context.Context, business model.Business, toOverride string) (string, error) {
	st := n.Status(business)
	if !st.Enabled {
		return "", notifications.WrapError(notifications.ErrChannelUnavailable, "WhatsApp notifications are disabled. Enable WHATSAPP_ENABLED=true first.")
	}
	if !st.CredentialsReady {
		return "", notifications.WrapError(notifications.ErrChannelUnavailable, st.Reason)
	}

	var targetDigits string
	if strings.TrimSpace(toOverride) != "" {
		digits, err := NormalizeWhatsAppPhone(toOverride)
		if err != nil {
			return "", notifications.WrapError(notifications.ErrInvalidRecipient, err.Error())
		}
		targetDigits = digits
	} else {
		owners := parseOwnerRecipients(n.cfg.To, business.Phone)
		if len(owners) == 0 {
			return "", notifications.WrapError(notifications.ErrChannelUnavailable, "No recipient configured. Enter a test phone number, set WHATSAPP_TO, or set Primary phone in Settings.")
		}
		targetDigits = owners[0]
	}

	sendCtx, cancel := context.WithTimeout(ctx, n.cfg.Timeout)
	defer cancel()

	msg := buildTestWhatsAppMessage(business, n.cfg.Provider, targetDigits)
	if err := n.sender.Send(sendCtx, msg); err != nil {
		return "", err
	}
	return FormatDisplayPhone(targetDigits), nil
}

// NoopNotifier is a safe disabled fallback when no WhatsApp notifier is configured.
type NoopNotifier struct{}

func NewNoopNotifier() *NoopNotifier { return &NoopNotifier{} }

func (NoopNotifier) ID() string   { return ChannelID }
func (NoopNotifier) Name() string { return "WhatsApp" }

func (NoopNotifier) Status(model.Business) Status {
	return Status{
		Enabled:    false,
		Provider:   ProviderMeta,
		Recipients: []string{},
		AuthMode:   "Meta Bearer access token (HTTPS)",
		Reason:     "WhatsApp notifications are disabled.",
	}
}

func (n NoopNotifier) ChannelStatus(b model.Business) notifications.ChannelStatus {
	return whatsappStatusToChannelStatus(n.Status(b))
}

func (NoopNotifier) NotifyBookingCreated(model.Business, model.Booking)               {}
func (NoopNotifier) NotifyBookingStatusUpdated(model.Business, model.Booking, string) {}
func (NoopNotifier) NotifyBookingDeleted(model.Business, model.Booking)               {}

func (NoopNotifier) SendTestMessage(context.Context, model.Business, string) (string, error) {
	return "", notifications.WrapError(notifications.ErrChannelUnavailable, "WhatsApp notifications are disabled.")
}

func (n NoopNotifier) SendTest(ctx context.Context, b model.Business, to string) (string, error) {
	return n.SendTestMessage(ctx, b, to)
}

func (NoopNotifier) Close(context.Context) error { return nil }
