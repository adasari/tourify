package notifications

import (
	"context"
	"errors"
	"testing"

	"boat-tourism/internal/model"
)

type stubChannel struct {
	id         string
	name       string
	enabled    bool
	created    int
	updated    int
	deleted    int
	testTarget string
	closed     bool
	testErr    error
}

func (s *stubChannel) ID() string   { return s.id }
func (s *stubChannel) Name() string { return s.name }
func (s *stubChannel) ChannelStatus(model.Business) ChannelStatus {
	return ChannelStatus{
		ID:          s.id,
		Name:        s.name,
		Enabled:     s.enabled,
		Configured:  s.enabled,
		Provider:    s.id + "_mock",
		Recipients:  []string{"target@example.com"},
		CanSendTest: s.enabled,
	}
}
func (s *stubChannel) NotifyBookingCreated(model.Business, model.Booking)               { s.created++ }
func (s *stubChannel) NotifyBookingStatusUpdated(model.Business, model.Booking, string) { s.updated++ }
func (s *stubChannel) NotifyBookingDeleted(model.Business, model.Booking)               { s.deleted++ }
func (s *stubChannel) SendTest(_ context.Context, _ model.Business, to string) (string, error) {
	if s.testErr != nil {
		return "", s.testErr
	}
	if to == "" {
		to = "default-target"
	}
	s.testTarget = to
	return to, nil
}
func (s *stubChannel) Close(context.Context) error {
	s.closed = true
	return nil
}

func TestDispatcherFanOutStatusesTestAndClose(t *testing.T) {
	ch1 := &stubChannel{id: "email", name: "Email", enabled: true}
	ch2 := &stubChannel{id: "whatsapp", name: "WhatsApp", enabled: false}
	dup := &stubChannel{id: "EMAIL", name: "Duplicate", enabled: true}

	d := NewDispatcher(nil, ch1, ch2, dup)
	if len(d.Channels()) != 2 {
		t.Fatalf("expected 2 unique channels, got %d", len(d.Channels()))
	}

	biz := model.Business{Name: "River & Reed"}
	bk := model.Booking{Reference: "RR-1", Status: "pending"}

	statuses := d.Statuses(biz)
	if len(statuses) != 2 || statuses[0].ID != "email" || statuses[1].ID != "whatsapp" {
		t.Fatalf("unexpected statuses order: %+v", statuses)
	}

	d.NotifyBookingCreated(biz, bk)
	d.NotifyBookingStatusUpdated(biz, bk, "pending")
	d.NotifyBookingDeleted(biz, bk)

	if ch1.created != 1 || ch1.updated != 1 || ch1.deleted != 1 {
		t.Fatalf("ch1 counts mismatch: %+v", ch1)
	}
	if ch2.created != 1 || ch2.updated != 1 || ch2.deleted != 1 {
		t.Fatalf("ch2 counts mismatch: %+v", ch2)
	}

	st, recipient, err := d.SendTest(context.Background(), "EMAIL", biz, "owner@gmail.com")
	if err != nil || st.ID != "email" || recipient != "owner@gmail.com" {
		t.Fatalf("SendTest email failed: st=%+v recipient=%q err=%v", st, recipient, err)
	}

	_, _, err = d.SendTest(context.Background(), "slack", biz, "")
	if !errors.Is(err, ErrChannelNotFound) {
		t.Fatalf("expected ErrChannelNotFound for unknown channel, got %v", err)
	}

	if err := d.Close(context.Background()); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if !ch1.closed || !ch2.closed {
		t.Fatalf("expected all channels to be closed")
	}
}
