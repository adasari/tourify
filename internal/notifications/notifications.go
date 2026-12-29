package notifications

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"boat-tourism/internal/model"
)

var (
	// ErrChannelNotFound indicates an unknown notification channel ID.
	ErrChannelNotFound = errors.New("notification channel not found")
	// ErrChannelUnavailable indicates the channel is disabled or missing required configuration.
	ErrChannelUnavailable = errors.New("notification channel is not available")
	// ErrInvalidRecipient indicates an invalid test recipient override value.
	ErrInvalidRecipient = errors.New("invalid notification recipient")
)

type codedError struct {
	sentinel error
	msg      string
}

func (e *codedError) Error() string { return e.msg }
func (e *codedError) Unwrap() error { return e.sentinel }

// WrapError associates a clean human-readable error message with a sentinel error category.
func WrapError(sentinel error, msg string) error {
	return &codedError{sentinel: sentinel, msg: msg}
}

// ChannelStatus is a safe, secret-free summary of a notification target for Admin UI and startup logs.
type ChannelStatus struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description,omitempty"`
	Enabled          bool     `json:"enabled"`
	Configured       bool     `json:"configured"`
	Provider         string   `json:"provider"`
	ProviderLabel    string   `json:"providerLabel,omitempty"`
	From             string   `json:"from"`
	Recipients       []string `json:"recipients"`
	NotifyCustomer   bool     `json:"notifyCustomer"`
	CustomerMode     string   `json:"customerMode,omitempty"`
	AuthMode         string   `json:"authMode"`
	CredentialsReady bool     `json:"credentialsReady"`
	CanSendTest      bool     `json:"canSendTest"`
	TestInputType    string   `json:"testInputType"`
	TestPlaceholder  string   `json:"testPlaceholder"`
	TestButtonLabel  string   `json:"testButtonLabel"`
	ConfigHint       string   `json:"configHint,omitempty"`
	CustomerTemplate string   `json:"customerTemplate,omitempty"`
	Reason           string   `json:"reason,omitempty"`
}

// Channel is the common interface implemented by every notification target (Email, WhatsApp, SMS, Slack, etc.).
// Adding a new notification target only requires implementing Channel and registering it with Dispatcher.
type Channel interface {
	ID() string
	Name() string
	ChannelStatus(business model.Business) ChannelStatus
	NotifyBookingCreated(business model.Business, booking model.Booking)
	NotifyBookingStatusUpdated(business model.Business, booking model.Booking, previousStatus string)
	NotifyBookingDeleted(business model.Business, booking model.Booking)
	SendTest(ctx context.Context, business model.Business, toOverride string) (string, error)
	Close(ctx context.Context) error
}

// Dispatcher fans out booking lifecycle events to all registered notification channels
// and routes channel-specific status and test requests by channel ID.
type Dispatcher struct {
	channels []Channel
	byID     map[string]Channel
}

// NewDispatcher creates a Dispatcher preserving registration order and deduplicating channel IDs.
func NewDispatcher(channels ...Channel) *Dispatcher {
	d := &Dispatcher{
		channels: make([]Channel, 0, len(channels)),
		byID:     make(map[string]Channel, len(channels)),
	}
	for _, ch := range channels {
		if ch == nil {
			continue
		}
		id := normalizeID(ch.ID())
		if id == "" {
			continue
		}
		if _, exists := d.byID[id]; exists {
			continue
		}
		d.channels = append(d.channels, ch)
		d.byID[id] = ch
	}
	return d
}

func normalizeID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

func (d *Dispatcher) Channels() []Channel {
	if d == nil {
		return nil
	}
	out := make([]Channel, len(d.channels))
	copy(out, d.channels)
	return out
}

func (d *Dispatcher) Channel(id string) (Channel, bool) {
	if d == nil {
		return nil, false
	}
	ch, ok := d.byID[normalizeID(id)]
	return ch, ok
}

func (d *Dispatcher) Statuses(business model.Business) []ChannelStatus {
	if d == nil || len(d.channels) == 0 {
		return []ChannelStatus{}
	}
	out := make([]ChannelStatus, 0, len(d.channels))
	for _, ch := range d.channels {
		st := ch.ChannelStatus(business)
		if st.ID == "" {
			st.ID = normalizeID(ch.ID())
		}
		if st.Name == "" {
			st.Name = ch.Name()
		}
		if st.Recipients == nil {
			st.Recipients = []string{}
		}
		out = append(out, st)
	}
	return out
}

func (d *Dispatcher) NotifyBookingCreated(business model.Business, booking model.Booking) {
	if d == nil {
		return
	}
	for _, ch := range d.channels {
		ch.NotifyBookingCreated(business, booking)
	}
}

func (d *Dispatcher) NotifyBookingStatusUpdated(business model.Business, booking model.Booking, previousStatus string) {
	if d == nil {
		return
	}
	for _, ch := range d.channels {
		ch.NotifyBookingStatusUpdated(business, booking, previousStatus)
	}
}

func (d *Dispatcher) NotifyBookingDeleted(business model.Business, booking model.Booking) {
	if d == nil {
		return
	}
	for _, ch := range d.channels {
		ch.NotifyBookingDeleted(business, booking)
	}
}

func (d *Dispatcher) SendTest(ctx context.Context, channelID string, business model.Business, toOverride string) (ChannelStatus, string, error) {
	ch, ok := d.Channel(channelID)
	if !ok {
		return ChannelStatus{}, "", fmt.Errorf("%w: %q", ErrChannelNotFound, channelID)
	}
	st := ch.ChannelStatus(business)
	recipient, err := ch.SendTest(ctx, business, toOverride)
	return st, recipient, err
}

func (d *Dispatcher) Close(ctx context.Context) error {
	if d == nil {
		return nil
	}
	var firstErr error
	for _, ch := range d.channels {
		if err := ch.Close(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
