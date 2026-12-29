package email

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"boat-tourism/internal/model"
	"boat-tourism/internal/notifications"
)

const ChannelID = "email"

var (
	_ notifications.Channel = (*AsyncNotifier)(nil)
	_ notifications.Channel = (*NoopNotifier)(nil)
)

const (
	defaultQueueSize   = 64
	defaultSendTimeout = 15 * time.Second
)

type Config struct {
	Enabled           bool
	Provider          string
	From              string
	To                string
	NotifyCustomer    bool
	Timeout           time.Duration
	APIKey            string
	GmailClientID     string
	GmailClientSecret string
	GmailRefreshToken string
}

type Status struct {
	Enabled          bool     `json:"enabled"`
	Configured       bool     `json:"configured"`
	Provider         string   `json:"provider"`
	From             string   `json:"from"`
	Recipients       []string `json:"recipients"`
	NotifyCustomer   bool     `json:"notifyCustomer"`
	AuthMode         string   `json:"authMode"`
	CredentialsReady bool     `json:"credentialsReady"`
	Reason           string   `json:"reason,omitempty"`
}

type Notifier interface {
	Status(business model.Business) Status
	NotifyBookingCreated(business model.Business, booking model.Booking)
	NotifyBookingStatusUpdated(business model.Business, booking model.Booking, previousStatus string)
	NotifyBookingDeleted(business model.Business, booking model.Booking)
	SendTestEmail(ctx context.Context, business model.Business, toOverride string) (string, error)
	Close(ctx context.Context) error
}

type sendJob struct {
	event string
	ref   string
	msg   Message
}

type AsyncNotifier struct {
	cfg    Config
	sender Sender

	mu     sync.RWMutex
	closed bool
	queue  chan sendJob
	done   chan struct{}
}

func NewNotifier(cfg Config) *AsyncNotifier {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultSendTimeout
	}
	if cfg.Provider == "" {
		cfg.Provider = ProviderBrevo
	}
	var sender Sender
	if cfg.Enabled {
		sender = newSenderFromConfig(cfg)
	}
	return NewNotifierWithSender(cfg, sender)
}

func NewNotifierWithSender(cfg Config, sender Sender) *AsyncNotifier {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultSendTimeout
	}
	if cfg.Provider == "" {
		cfg.Provider = ProviderBrevo
	}
	n := &AsyncNotifier{
		cfg:    cfg,
		sender: sender,
	}
	if cfg.Enabled && sender != nil {
		n.queue = make(chan sendJob, defaultQueueSize)
		n.done = make(chan struct{})
		go n.worker()
	}
	return n
}

func newSenderFromConfig(cfg Config) Sender {
	client := &http.Client{Timeout: cfg.Timeout}
	switch cfg.Provider {
	case ProviderResend:
		return &ResendSender{
			APIKey: cfg.APIKey,
			Client: client,
		}
	case ProviderBrevo:
		return &BrevoSender{
			APIKey: cfg.APIKey,
			Client: client,
		}
	case ProviderGmailAPI:
		return &GmailAPISender{
			ClientID:     cfg.GmailClientID,
			ClientSecret: cfg.GmailClientSecret,
			RefreshToken: cfg.GmailRefreshToken,
			Client:       client,
		}
	default:
		return nil
	}
}

func (n *AsyncNotifier) worker() {
	defer close(n.done)
	for job := range n.queue {
		ctx, cancel := context.WithTimeout(context.Background(), n.cfg.Timeout)
		err := n.sender.Send(ctx, job.msg)
		cancel()
		if err != nil {
			log.Printf("WARN: email send failed (event=%s ref=%s provider=%s): %v", job.event, job.ref, n.cfg.Provider, err)
		}
	}
}

func (n *AsyncNotifier) enqueue(event, ref string, msg Message) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.closed || n.queue == nil {
		return
	}
	select {
	case n.queue <- sendJob{event: event, ref: ref, msg: msg}:
	default:
		log.Printf("WARN: email queue full; dropping notification (event=%s ref=%s)", event, ref)
	}
}

func (n *AsyncNotifier) resolveFrom(business model.Business) string {
	if from := sanitizeHeader(n.cfg.From); from != "" {
		return from
	}
	if emailAddr := sanitizeHeader(business.Email); emailAddr != "" {
		return emailAddr
	}
	return ""
}

func (n *AsyncNotifier) resolveOwnerRecipients(business model.Business) []string {
	if configured := parseRecipients(n.cfg.To); len(configured) > 0 {
		return configured
	}
	return parseRecipients(business.Email)
}

func (n *AsyncNotifier) resolveReplyToOwner(business model.Business, ownerRecipients []string) string {
	if emailAddr := sanitizeHeader(business.Email); emailAddr != "" {
		return emailAddr
	}
	if len(ownerRecipients) > 0 {
		return ownerRecipients[0]
	}
	return ""
}

func (n *AsyncNotifier) credentialsReady() (bool, string) {
	switch n.cfg.Provider {
	case ProviderResend:
		if strings.TrimSpace(n.cfg.APIKey) == "" {
			return false, "Set EMAIL_API_KEY with your Resend send-only API key."
		}
		return true, ""
	case ProviderBrevo:
		if strings.TrimSpace(n.cfg.APIKey) == "" {
			return false, "Set EMAIL_API_KEY with your Brevo transactional API key."
		}
		return true, ""
	case ProviderGmailAPI:
		var missing []string
		if strings.TrimSpace(n.cfg.GmailClientID) == "" {
			missing = append(missing, "GMAIL_CLIENT_ID")
		}
		if strings.TrimSpace(n.cfg.GmailClientSecret) == "" {
			missing = append(missing, "GMAIL_CLIENT_SECRET")
		}
		if strings.TrimSpace(n.cfg.GmailRefreshToken) == "" {
			missing = append(missing, "GMAIL_REFRESH_TOKEN")
		}
		if len(missing) > 0 {
			return false, fmt.Sprintf("Set %s for Gmail OAuth2 API (gmail.send scope).", strings.Join(missing, ", "))
		}
		return true, ""
	default:
		return false, fmt.Sprintf("Unsupported email provider %q.", n.cfg.Provider)
	}
}

func (n *AsyncNotifier) authModeLabel() string {
	switch n.cfg.Provider {
	case ProviderGmailAPI:
		return "OAuth2 refresh token (gmail.send scope)"
	case ProviderResend, ProviderBrevo:
		return "Scoped API key (HTTPS)"
	default:
		return "Unknown"
	}
}

func (n *AsyncNotifier) Status(business model.Business) Status {
	fromAddr := n.resolveFrom(business)
	recipients := n.resolveOwnerRecipients(business)
	credsOK, credsReason := n.credentialsReady()

	st := Status{
		Enabled:          n.cfg.Enabled,
		Provider:         n.cfg.Provider,
		From:             fromAddr,
		Recipients:       recipients,
		NotifyCustomer:   n.cfg.NotifyCustomer,
		AuthMode:         n.authModeLabel(),
		CredentialsReady: credsOK,
	}

	if !n.cfg.Enabled {
		st.Reason = "Email notifications are disabled. Set notifications.email.enabled=true in service-config.json or EMAIL_ENABLED=true."
		return st
	}
	if !credsOK {
		st.Reason = credsReason
		return st
	}
	if n.cfg.Provider != ProviderGmailAPI && fromAddr == "" {
		st.Reason = "Set EMAIL_FROM (verified sender address) or configure Contact email in Settings."
		return st
	}
	if len(recipients) == 0 {
		st.Reason = "Set EMAIL_TO (your Gmail address) or enter Contact email in Settings."
		return st
	}

	st.Configured = true
	return st
}

func formatEmailProviderLabel(provider string) string {
	switch provider {
	case ProviderBrevo:
		return "Brevo API"
	case ProviderResend:
		return "Resend API"
	case ProviderGmailAPI:
		return "Gmail OAuth2 API"
	default:
		return provider
	}
}

func emailStatusToChannelStatus(st Status) notifications.ChannelStatus {
	fromDisplay := st.From
	if fromDisplay == "" && st.Provider == ProviderGmailAPI {
		fromDisplay = "Authenticated Gmail account"
	}
	customerMode := "Owner alerts only"
	if st.NotifyCustomer {
		customerMode = "Enabled (when guest shares email)"
	}
	canTest := st.Enabled && st.CredentialsReady && (st.Provider == ProviderGmailAPI || st.From != "")
	return notifications.ChannelStatus{
		ID:               ChannelID,
		Name:             "Email",
		Description:      "Sends Gmail & guest email alerts for new bookings, status updates, and cancellations using scoped API keys or Gmail OAuth2 (never raw email passwords).",
		Enabled:          st.Enabled,
		Configured:       st.Configured,
		Provider:         st.Provider,
		ProviderLabel:    formatEmailProviderLabel(st.Provider),
		From:             fromDisplay,
		Recipients:       st.Recipients,
		NotifyCustomer:   st.NotifyCustomer,
		CustomerMode:     customerMode,
		AuthMode:         st.AuthMode,
		CredentialsReady: st.CredentialsReady,
		CanSendTest:      canTest,
		TestInputType:    "email",
		TestPlaceholder:  "Leave blank to send to owner recipient(s)",
		TestButtonLabel:  "Send test email",
		ConfigHint:       "Configure via service-config.json (notifications.email) and env vars: EMAIL_ENABLED, EMAIL_PROVIDER, EMAIL_API_KEY (or GMAIL_* OAuth2 vars).",
		Reason:           st.Reason,
	}
}

func (*AsyncNotifier) ID() string   { return ChannelID }
func (*AsyncNotifier) Name() string { return "Email" }

func (n *AsyncNotifier) ChannelStatus(business model.Business) notifications.ChannelStatus {
	return emailStatusToChannelStatus(n.Status(business))
}

func (n *AsyncNotifier) SendTest(ctx context.Context, business model.Business, toOverride string) (string, error) {
	return n.SendTestEmail(ctx, business, toOverride)
}

func (n *AsyncNotifier) NotifyBookingCreated(business model.Business, booking model.Booking) {
	st := n.Status(business)
	if !st.Enabled || !st.CredentialsReady || n.sender == nil {
		return
	}
	if n.cfg.Provider != ProviderGmailAPI && st.From == "" {
		return
	}

	if len(st.Recipients) > 0 {
		ownerMsg := buildOwnerBookingCreatedEmail(business, booking, st.From, st.Recipients)
		n.enqueue("booking_created.owner", booking.Reference, ownerMsg)
	}
	if n.cfg.NotifyCustomer {
		if custEmail, err := model.ValidateEmail(booking.CustomerEmail, "Customer email", true); err == nil && custEmail != "" {
			booking.CustomerEmail = custEmail
			replyTo := n.resolveReplyToOwner(business, st.Recipients)
			custMsg := buildCustomerBookingCreatedEmail(business, booking, st.From, replyTo)
			n.enqueue("booking_created.customer", booking.Reference, custMsg)
		}
	}
}

func (n *AsyncNotifier) NotifyBookingStatusUpdated(business model.Business, booking model.Booking, previousStatus string) {
	if strings.EqualFold(strings.TrimSpace(previousStatus), strings.TrimSpace(booking.Status)) {
		return
	}
	st := n.Status(business)
	if !st.Enabled || !st.CredentialsReady || n.sender == nil {
		return
	}
	if n.cfg.Provider != ProviderGmailAPI && st.From == "" {
		return
	}

	if len(st.Recipients) > 0 {
		ownerMsg := buildOwnerStatusUpdatedEmail(business, booking, previousStatus, st.From, st.Recipients)
		n.enqueue("booking_status_updated.owner", booking.Reference, ownerMsg)
	}
	if n.cfg.NotifyCustomer {
		if custEmail, err := model.ValidateEmail(booking.CustomerEmail, "Customer email", true); err == nil && custEmail != "" {
			booking.CustomerEmail = custEmail
			replyTo := n.resolveReplyToOwner(business, st.Recipients)
			custMsg := buildCustomerStatusUpdatedEmail(business, booking, st.From, replyTo)
			n.enqueue("booking_status_updated.customer", booking.Reference, custMsg)
		}
	}
}

func (n *AsyncNotifier) NotifyBookingDeleted(business model.Business, booking model.Booking) {
	st := n.Status(business)
	if !st.Enabled || !st.CredentialsReady || n.sender == nil {
		return
	}
	if n.cfg.Provider != ProviderGmailAPI && st.From == "" {
		return
	}

	if len(st.Recipients) > 0 {
		ownerMsg := buildOwnerBookingDeletedEmail(business, booking, st.From, st.Recipients)
		n.enqueue("booking_deleted.owner", booking.Reference, ownerMsg)
	}

	// Only notify the customer if the deleted booking was still active (pending or confirmed).
	// Deleting historical completed or already-cancelled records is owner-only audit traffic.
	prevStatus := strings.ToLower(strings.TrimSpace(booking.Status))
	if n.cfg.NotifyCustomer && (prevStatus == "pending" || prevStatus == "confirmed") {
		if custEmail, err := model.ValidateEmail(booking.CustomerEmail, "Customer email", true); err == nil && custEmail != "" {
			booking.CustomerEmail = custEmail
			replyTo := n.resolveReplyToOwner(business, st.Recipients)
			custMsg := buildCustomerBookingDeletedEmail(business, booking, st.From, replyTo)
			n.enqueue("booking_deleted.customer", booking.Reference, custMsg)
		}
	}
}

func (n *AsyncNotifier) SendTestEmail(ctx context.Context, business model.Business, toOverride string) (string, error) {
	st := n.Status(business)
	if !st.Enabled {
		return "", notifications.WrapError(notifications.ErrChannelUnavailable, st.Reason)
	}
	if !st.CredentialsReady {
		return "", notifications.WrapError(notifications.ErrChannelUnavailable, st.Reason)
	}
	if n.cfg.Provider != ProviderGmailAPI && st.From == "" {
		return "", notifications.WrapError(notifications.ErrChannelUnavailable, st.Reason)
	}
	if n.sender == nil {
		return "", notifications.WrapError(notifications.ErrChannelUnavailable, "Email sender is not initialized.")
	}

	target := ""
	if strings.TrimSpace(toOverride) != "" {
		valid, err := model.ValidateEmail(sanitizeHeader(toOverride), "Recipient email", false)
		if err != nil {
			return "", notifications.WrapError(notifications.ErrInvalidRecipient, err.Error())
		}
		target = valid
	} else if len(st.Recipients) > 0 {
		target = st.Recipients[0]
	} else {
		return "", notifications.WrapError(notifications.ErrChannelUnavailable, "Provide a recipient email or configure EMAIL_TO / Contact email in Settings.")
	}

	sendCtx, cancel := context.WithTimeout(ctx, n.cfg.Timeout)
	defer cancel()
	msg := buildTestEmail(business, st, st.From, target)
	if err := n.sender.Send(sendCtx, msg); err != nil {
		return "", err
	}
	return target, nil
}

func (n *AsyncNotifier) Close(ctx context.Context) error {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return nil
	}
	n.closed = true
	q := n.queue
	done := n.done
	if q != nil {
		close(q)
	}
	n.mu.Unlock()

	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

/* ==================== NoopNotifier ==================== */

type NoopNotifier struct{}

func NewNoopNotifier() *NoopNotifier { return &NoopNotifier{} }

func (NoopNotifier) Status(model.Business) Status {
	return Status{
		Enabled:    false,
		Provider:   ProviderBrevo,
		Recipients: []string{},
		AuthMode:   "Scoped API key (HTTPS)",
		Reason:     "Email notifications are disabled.",
	}
}

func (NoopNotifier) ID() string   { return ChannelID }
func (NoopNotifier) Name() string { return "Email" }

func (n NoopNotifier) ChannelStatus(b model.Business) notifications.ChannelStatus {
	return emailStatusToChannelStatus(n.Status(b))
}

func (NoopNotifier) NotifyBookingCreated(model.Business, model.Booking)               {}
func (NoopNotifier) NotifyBookingStatusUpdated(model.Business, model.Booking, string) {}
func (NoopNotifier) NotifyBookingDeleted(model.Business, model.Booking)               {}
func (NoopNotifier) SendTestEmail(context.Context, model.Business, string) (string, error) {
	return "", notifications.WrapError(notifications.ErrChannelUnavailable, "Email notifications are disabled.")
}
func (n NoopNotifier) SendTest(ctx context.Context, b model.Business, to string) (string, error) {
	return n.SendTestEmail(ctx, b, to)
}
func (NoopNotifier) Close(context.Context) error { return nil }
