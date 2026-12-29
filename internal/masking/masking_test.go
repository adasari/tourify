package masking

import (
	"testing"

	"boat-tourism/internal/model"
)

func TestMaskName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"A", "A***"},
		{"Maya", "M***"},
		{"Aarav Sharma", "A**** S*****"},
		{"Sri  Lakshmi  Devi", "S*** L****** D***"},
	}
	for _, tc := range cases {
		if got := MaskName(tc.in); got != tc.want {
			t.Errorf("MaskName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"aarav@example.com", "a***@e***.com"},
		{"a@b.in", "a***@b***.in"},
		{"invalid", "i***"},
	}
	for _, tc := range cases {
		if got := MaskEmail(tc.in); got != tc.want {
			t.Errorf("MaskEmail(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMaskPhone(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"123", "****"},
		{"+91 98765 43210", "+91 ******3210"},
		{"9876543210", "******3210"},
	}
	for _, tc := range cases {
		if got := MaskPhone(tc.in); got != tc.want {
			t.Errorf("MaskPhone(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatBookingForAdmin(t *testing.T) {
	b := model.Booking{
		ID:            7,
		Reference:     "RR-20260401-ABCD",
		CustomerName:  "Priya Nair",
		CustomerPhone: "+91 98765 43210",
		CustomerEmail: "priya@example.com",
		PackageID:     "morning-cruise",
		PackageName:   "Morning Cruise",
		TravelDate:    "2026-05-01",
		Guests:        4,
		Notes:         "Window seat",
		Status:        "pending",
		CreatedAt:     "2026-04-01T10:00:00Z",
	}

	masked := FormatBookingForAdmin(b, false)
	if !masked.Masked {
		t.Fatalf("expected masked=true")
	}
	if masked.CustomerName != "P**** N***" {
		t.Errorf("masked name = %q", masked.CustomerName)
	}
	if masked.CustomerPhone != "+91 ******3210" {
		t.Errorf("masked phone = %q", masked.CustomerPhone)
	}
	if masked.CustomerEmail != "p***@e***.com" {
		t.Errorf("masked email = %q", masked.CustomerEmail)
	}

	revealed := FormatBookingForAdmin(b, true)
	if revealed.Masked {
		t.Fatalf("expected masked=false")
	}
	if revealed.CustomerName != b.CustomerName || revealed.CustomerPhone != b.CustomerPhone || revealed.CustomerEmail != b.CustomerEmail {
		t.Errorf("revealed booking did not preserve raw PII: %+v", revealed)
	}
}
