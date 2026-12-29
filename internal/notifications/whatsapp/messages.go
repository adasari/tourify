package whatsapp

import (
	"fmt"
	"strings"
	"time"

	"boat-tourism/internal/model"
)

func businessLabel(b model.Business) string {
	if name := strings.TrimSpace(b.Name); name != "" {
		return name
	}
	return "River & Reed"
}

func formatStatusTitle(status string) string {
	s := strings.TrimSpace(strings.ToLower(status))
	if s == "" {
		return "Pending"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func buildOwnerBookingCreatedMessage(b model.Business, bk model.Booking, toDigits string) Message {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*New Booking Request — %s*\n", businessLabel(b))
	fmt.Fprintf(&sb, "Ref: *%s*\n", bk.Reference)
	fmt.Fprintf(&sb, "Package: %s\n", bk.PackageName)
	fmt.Fprintf(&sb, "Date: %s\n", bk.TravelDate)
	fmt.Fprintf(&sb, "Guests: %d\n", bk.Guests)
	fmt.Fprintf(&sb, "Guest: %s (%s)\n", bk.CustomerName, bk.CustomerPhone)
	if strings.TrimSpace(bk.CustomerEmail) != "" {
		fmt.Fprintf(&sb, "Email: %s\n", bk.CustomerEmail)
	}
	if strings.TrimSpace(bk.Notes) != "" {
		fmt.Fprintf(&sb, "Notes: %s\n", strings.TrimSpace(bk.Notes))
	}
	fmt.Fprintf(&sb, "Status: %s\n", formatStatusTitle(bk.Status))
	sb.WriteString("Manage in /admin -> Bookings.")
	return Message{To: toDigits, Body: sb.String()}
}

func buildCustomerBookingCreatedMessage(b model.Business, bk model.Booking, toDigits, tmplName, tmplLang string) Message {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*Booking Request Received — %s*\n", businessLabel(b))
	fmt.Fprintf(&sb, "Hi %s, thank you for booking with us!\n", bk.CustomerName)
	fmt.Fprintf(&sb, "Ref: *%s*\n", bk.Reference)
	fmt.Fprintf(&sb, "Package: %s\n", bk.PackageName)
	fmt.Fprintf(&sb, "Date: %s\n", bk.TravelDate)
	fmt.Fprintf(&sb, "Guests: %d\n", bk.Guests)
	sb.WriteString("Status: Pending confirmation\n")
	if strings.TrimSpace(b.Phone) != "" {
		fmt.Fprintf(&sb, "Questions? Call/WhatsApp: %s", b.Phone)
	}
	msg := Message{To: toDigits, Body: sb.String()}
	applyCustomerTemplate(&msg, tmplName, tmplLang, bk, "Pending confirmation")
	return msg
}

func buildOwnerStatusUpdatedMessage(b model.Business, bk model.Booking, prevStatus, toDigits string) Message {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*Booking Status Updated — %s*\n", businessLabel(b))
	fmt.Fprintf(&sb, "Ref: *%s*\n", bk.Reference)
	fmt.Fprintf(&sb, "Status: %s → *%s*\n", formatStatusTitle(prevStatus), formatStatusTitle(bk.Status))
	fmt.Fprintf(&sb, "Package: %s\n", bk.PackageName)
	fmt.Fprintf(&sb, "Date: %s (%d guests)\n", bk.TravelDate, bk.Guests)
	fmt.Fprintf(&sb, "Guest: %s (%s)", bk.CustomerName, bk.CustomerPhone)
	return Message{To: toDigits, Body: sb.String()}
}

func buildCustomerStatusUpdatedMessage(b model.Business, bk model.Booking, toDigits, tmplName, tmplLang string) Message {
	status := strings.ToLower(strings.TrimSpace(bk.Status))
	heading := fmt.Sprintf("Booking Update — %s", businessLabel(b))
	lead := fmt.Sprintf("Hi %s, your booking status is now *%s*.", bk.CustomerName, formatStatusTitle(status))
	switch status {
	case "confirmed":
		heading = fmt.Sprintf("Booking Confirmed — %s", businessLabel(b))
		lead = fmt.Sprintf("Hi %s, great news! Your booking is *confirmed*.", bk.CustomerName)
	case "completed":
		heading = fmt.Sprintf("Thank You for Choosing Us — %s", businessLabel(b))
		lead = fmt.Sprintf("Hi %s, thank you for choosing us! We hope you had a wonderful experience.", bk.CustomerName)
	case "cancelled":
		heading = fmt.Sprintf("Booking Cancelled — %s", businessLabel(b))
		lead = fmt.Sprintf("Hi %s, your booking has been *cancelled*. Reach out anytime to reschedule.", bk.CustomerName)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "*%s*\n%s\n", heading, lead)
	fmt.Fprintf(&sb, "Ref: *%s*\n", bk.Reference)
	fmt.Fprintf(&sb, "Package: %s\n", bk.PackageName)
	fmt.Fprintf(&sb, "Date: %s (%d guests)\n", bk.TravelDate, bk.Guests)
	if status == "confirmed" && strings.TrimSpace(b.Address) != "" {
		fmt.Fprintf(&sb, "Location: %s\n", b.Address)
	}
	if strings.TrimSpace(b.Phone) != "" {
		fmt.Fprintf(&sb, "Contact: %s", b.Phone)
	}

	msg := Message{To: toDigits, Body: sb.String()}
	applyCustomerTemplate(&msg, tmplName, tmplLang, bk, formatStatusTitle(status))
	return msg
}

func buildOwnerBookingDeletedMessage(b model.Business, bk model.Booking, toDigits string) Message {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*Booking Deleted — %s*\n", businessLabel(b))
	fmt.Fprintf(&sb, "Ref: *%s* (was %s)\n", bk.Reference, formatStatusTitle(bk.Status))
	fmt.Fprintf(&sb, "Package: %s\n", bk.PackageName)
	fmt.Fprintf(&sb, "Date: %s (%d guests)\n", bk.TravelDate, bk.Guests)
	fmt.Fprintf(&sb, "Guest: %s (%s)", bk.CustomerName, bk.CustomerPhone)
	return Message{To: toDigits, Body: sb.String()}
}

func buildCustomerBookingDeletedMessage(b model.Business, bk model.Booking, toDigits, tmplName, tmplLang string) Message {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*Booking Cancelled — %s*\n", businessLabel(b))
	fmt.Fprintf(&sb, "Hi %s, your booking has been cancelled by our team.\n", bk.CustomerName)
	fmt.Fprintf(&sb, "Ref: *%s*\n", bk.Reference)
	fmt.Fprintf(&sb, "Package: %s\n", bk.PackageName)
	fmt.Fprintf(&sb, "Date: %s (%d guests)\n", bk.TravelDate, bk.Guests)
	if strings.TrimSpace(b.Phone) != "" {
		fmt.Fprintf(&sb, "Need to reschedule? Call/WhatsApp: %s", b.Phone)
	}
	msg := Message{To: toDigits, Body: sb.String()}
	applyCustomerTemplate(&msg, tmplName, tmplLang, bk, "Cancelled")
	return msg
}

func buildTestWhatsAppMessage(b model.Business, provider, toDigits string) Message {
	now := time.Now().UTC().Format("2006-01-02 15:04 UTC")
	body := fmt.Sprintf("*Test WhatsApp Notification — %s*\nYour WhatsApp notifications are working via *%s*.\nSent at: %s",
		businessLabel(b), provider, now)
	return Message{To: toDigits, Body: body}
}

func applyCustomerTemplate(msg *Message, tmplName, tmplLang string, bk model.Booking, statusLabel string) {
	tmplName = strings.TrimSpace(tmplName)
	if tmplName == "" {
		return
	}
	msg.TemplateName = tmplName
	msg.TemplateLang = strings.TrimSpace(tmplLang)
	if msg.TemplateLang == "" {
		msg.TemplateLang = "en"
	}
	msg.TemplateParams = []string{
		bk.CustomerName,
		bk.Reference,
		bk.PackageName,
		bk.TravelDate,
		statusLabel,
	}
}
