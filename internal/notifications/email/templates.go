package email

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"boat-tourism/internal/model"
)

type kvRow struct {
	Label string
	Value string
}

type emailTemplateData struct {
	BusinessName string
	Subtitle     string
	BadgeText    string
	BadgeBg      string
	BadgeColor   string
	Heading      string
	Intro        string
	Rows         []kvRow
	Notes        string
	FooterNote   string
	ContactLine  string
}

var htmlEmailTmpl = template.Must(template.New("booking-email").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>{{.Heading}}</title>
</head>
<body style="margin:0;padding:20px 12px;background:#f4f5f0;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#172721;">
  <table role="presentation" cellpadding="0" cellspacing="0" width="100%" style="max-width:600px;margin:0 auto;background:#ffffff;border:1px solid #d9e0d5;border-radius:12px;overflow:hidden;">
    <tr>
      <td style="background:#17352b;padding:22px 26px;color:#ffffff;">
        <div style="font-size:19px;font-weight:700;letter-spacing:-0.01em;">{{.BusinessName}}</div>
        {{if .Subtitle}}<div style="font-size:12px;color:#cce0cf;margin-top:4px;letter-spacing:0.06em;text-transform:uppercase;">{{.Subtitle}}</div>{{end}}
      </td>
    </tr>
    <tr>
      <td style="padding:24px 26px;">
        {{if .BadgeText}}
        <span style="display:inline-block;padding:5px 12px;border-radius:999px;font-size:12px;font-weight:700;background:{{.BadgeBg}};color:{{.BadgeColor}};margin-bottom:14px;">{{.BadgeText}}</span>
        {{end}}
        <h1 style="margin:0 0 10px 0;font-size:21px;line-height:1.3;color:#172721;">{{.Heading}}</h1>
        <p style="margin:0 0 18px 0;font-size:15px;line-height:1.6;color:#3b4d45;">{{.Intro}}</p>

        {{if .Rows}}
        <table role="presentation" cellpadding="0" cellspacing="0" width="100%" style="border-collapse:collapse;border:1px solid #e1e7dd;border-radius:8px;overflow:hidden;">
          {{range .Rows}}
          <tr>
            <td style="padding:10px 14px;width:36%;font-size:13px;font-weight:600;color:#4f6259;background:#f8faf6;border-bottom:1px solid #e6ece2;vertical-align:top;">{{.Label}}</td>
            <td style="padding:10px 14px;font-size:14px;color:#172721;border-bottom:1px solid #e6ece2;vertical-align:top;word-break:break-word;">{{.Value}}</td>
          </tr>
          {{end}}
        </table>
        {{end}}

        {{if .Notes}}
        <div style="margin-top:16px;padding:12px 14px;background:#f8faf6;border-left:3px solid #234e43;border-radius:4px;">
          <div style="font-size:12px;font-weight:700;text-transform:uppercase;letter-spacing:0.05em;color:#4f6259;margin-bottom:4px;">Guest Notes</div>
          <div style="font-size:14px;line-height:1.55;color:#172721;white-space:pre-line;">{{.Notes}}</div>
        </div>
        {{end}}

        {{if .FooterNote}}
        <p style="margin:20px 0 0 0;font-size:14px;line-height:1.6;color:#3b4d45;">{{.FooterNote}}</p>
        {{end}}
      </td>
    </tr>
    <tr>
      <td style="padding:14px 26px;background:#f8faf6;border-top:1px solid #e6ece2;font-size:12px;line-height:1.5;color:#5a6d64;">
        {{.ContactLine}}
      </td>
    </tr>
  </table>
</body>
</html>`))

func businessDisplayName(b model.Business) string {
	if name := strings.TrimSpace(b.Name); name != "" {
		return name
	}
	return "River & Reed"
}

func businessSubtitle(b model.Business) string {
	parts := make([]string, 0, 2)
	if v := strings.TrimSpace(b.Village); v != "" {
		parts = append(parts, v)
	}
	if r := strings.TrimSpace(b.Region); r != "" {
		parts = append(parts, r)
	}
	return strings.Join(parts, " · ")
}

func businessContactLine(b model.Business) string {
	parts := []string{businessDisplayName(b)}
	if p := strings.TrimSpace(b.Phone); p != "" {
		parts = append(parts, "Phone: "+p)
	}
	if h := strings.TrimSpace(b.Hours); h != "" {
		parts = append(parts, "Hours: "+h)
	}
	if a := strings.TrimSpace(b.Address); a != "" {
		parts = append(parts, a)
	}
	return strings.Join(parts, " · ")
}

func statusTitle(status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	if s == "" {
		return "Pending"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func statusStyle(status string) (bg, fg string) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "confirmed":
		return "#d6f0de", "#124d29"
	case "completed":
		return "#d8e7fa", "#143f75"
	case "cancelled", "deleted":
		return "#fcdfd9", "#822018"
	default:
		return "#fef0c7", "#6e4a05"
	}
}

func renderEmailBodies(data emailTemplateData) (textBody, htmlBody string) {
	var text strings.Builder
	fmt.Fprintf(&text, "%s\n", data.Heading)
	if data.BadgeText != "" {
		fmt.Fprintf(&text, "[%s]\n", data.BadgeText)
	}
	fmt.Fprintf(&text, "\n%s\n\n", data.Intro)
	for _, row := range data.Rows {
		fmt.Fprintf(&text, "%s: %s\n", row.Label, row.Value)
	}
	if strings.TrimSpace(data.Notes) != "" {
		fmt.Fprintf(&text, "\nGuest Notes:\n%s\n", data.Notes)
	}
	if strings.TrimSpace(data.FooterNote) != "" {
		fmt.Fprintf(&text, "\n%s\n", data.FooterNote)
	}
	if strings.TrimSpace(data.ContactLine) != "" {
		fmt.Fprintf(&text, "\n--\n%s\n", data.ContactLine)
	}

	var htmlBuf bytes.Buffer
	if err := htmlEmailTmpl.Execute(&htmlBuf, data); err == nil {
		htmlBody = htmlBuf.String()
	}
	return text.String(), htmlBody
}

func bookingDetailRows(b model.Booking, includeCustomer bool) []kvRow {
	rows := []kvRow{
		{Label: "Reference", Value: b.Reference},
		{Label: "Package", Value: b.PackageName},
		{Label: "Preferred Date", Value: b.TravelDate},
		{Label: "Guests", Value: fmt.Sprintf("%d", b.Guests)},
		{Label: "Status", Value: statusTitle(b.Status)},
	}
	if includeCustomer {
		rows = append(rows,
			kvRow{Label: "Guest Name", Value: b.CustomerName},
			kvRow{Label: "Phone", Value: b.CustomerPhone},
		)
		if strings.TrimSpace(b.CustomerEmail) != "" {
			rows = append(rows, kvRow{Label: "Guest Email", Value: b.CustomerEmail})
		}
	}
	return rows
}

func buildOwnerBookingCreatedEmail(b model.Business, booking model.Booking, fromAddr string, to []string) Message {
	name := businessDisplayName(b)
	bg, fg := statusStyle(booking.Status)
	data := emailTemplateData{
		BusinessName: name,
		Subtitle:     businessSubtitle(b),
		BadgeText:    "New Booking · " + statusTitle(booking.Status),
		BadgeBg:      bg,
		BadgeColor:   fg,
		Heading:      fmt.Sprintf("New booking request from %s", booking.CustomerName),
		Intro:        "A new booking request was submitted on your website. Open the Admin dashboard to confirm or update the status.",
		Rows:         bookingDetailRows(booking, true),
		Notes:        booking.Notes,
		FooterNote:   "Tip: Reply directly to this email if the guest provided an email address, or call/WhatsApp them using the phone number above.",
		ContactLine:  businessContactLine(b),
	}
	textBody, htmlBody := renderEmailBodies(data)
	return Message{
		FromName: name,
		FromAddr: fromAddr,
		To:       to,
		ReplyTo:  booking.CustomerEmail,
		Subject:  fmt.Sprintf("[%s] New Booking Request · %s (%s)", name, booking.Reference, booking.PackageName),
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

func buildCustomerBookingCreatedEmail(b model.Business, booking model.Booking, fromAddr, replyTo string) Message {
	name := businessDisplayName(b)
	bg, fg := statusStyle(booking.Status)
	data := emailTemplateData{
		BusinessName: name,
		Subtitle:     businessSubtitle(b),
		BadgeText:    "Request Received · " + statusTitle(booking.Status),
		BadgeBg:      bg,
		BadgeColor:   fg,
		Heading:      fmt.Sprintf("We received your booking request, %s!", booking.CustomerName),
		Intro:        fmt.Sprintf("Thank you for choosing %s. No advance payment is needed right now — our team will check availability and confirm shortly.", name),
		Rows:         bookingDetailRows(booking, false),
		Notes:        booking.Notes,
		FooterNote:   "If you have any questions or need to change your preferred date or group size, reply to this email or contact our team.",
		ContactLine:  businessContactLine(b),
	}
	textBody, htmlBody := renderEmailBodies(data)
	return Message{
		FromName: name,
		FromAddr: fromAddr,
		To:       []string{booking.CustomerEmail},
		ReplyTo:  replyTo,
		Subject:  fmt.Sprintf("Booking Request Received · %s — %s", booking.Reference, name),
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

func buildOwnerStatusUpdatedEmail(b model.Business, booking model.Booking, previousStatus, fromAddr string, to []string) Message {
	name := businessDisplayName(b)
	bg, fg := statusStyle(booking.Status)
	transition := statusTitle(booking.Status)
	if strings.TrimSpace(previousStatus) != "" && !strings.EqualFold(previousStatus, booking.Status) {
		transition = fmt.Sprintf("%s → %s", statusTitle(previousStatus), statusTitle(booking.Status))
	}
	rows := bookingDetailRows(booking, true)
	rows[4].Value = transition

	data := emailTemplateData{
		BusinessName: name,
		Subtitle:     businessSubtitle(b),
		BadgeText:    "Status Updated · " + transition,
		BadgeBg:      bg,
		BadgeColor:   fg,
		Heading:      fmt.Sprintf("Booking %s is now %s", booking.Reference, statusTitle(booking.Status)),
		Intro:        "A booking status was updated in the Admin dashboard.",
		Rows:         rows,
		Notes:        booking.Notes,
		ContactLine:  businessContactLine(b),
	}
	textBody, htmlBody := renderEmailBodies(data)
	return Message{
		FromName: name,
		FromAddr: fromAddr,
		To:       to,
		ReplyTo:  booking.CustomerEmail,
		Subject:  fmt.Sprintf("[%s] Booking %s · %s (%s)", name, statusTitle(booking.Status), booking.Reference, booking.PackageName),
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

func buildCustomerStatusUpdatedEmail(b model.Business, booking model.Booking, fromAddr, replyTo string) Message {
	name := businessDisplayName(b)
	status := strings.ToLower(strings.TrimSpace(booking.Status))
	bg, fg := statusStyle(status)

	var subject, heading, intro, footer string
	switch status {
	case "confirmed":
		subject = fmt.Sprintf("Booking Confirmed · %s — %s", booking.Reference, name)
		heading = fmt.Sprintf("Your booking is confirmed, %s!", booking.CustomerName)
		intro = fmt.Sprintf("Great news — your booking with %s has been confirmed. Please reach out if you need any extra details ahead of time.", name)
		footer = "Need directions or want to adjust timing? Reach out to our team anytime."
	case "completed":
		subject = fmt.Sprintf("Thank You for Choosing Us · %s — %s", booking.Reference, name)
		heading = fmt.Sprintf("Thank you for choosing %s, %s!", name, booking.CustomerName)
		intro = "We hope you had a wonderful and memorable experience with us. Your booking has been marked as completed."
		footer = "We'd love to welcome you, your friends, and your family back anytime."
	case "cancelled":
		subject = fmt.Sprintf("Booking Cancelled · %s — %s", booking.Reference, name)
		heading = fmt.Sprintf("Your booking %s has been cancelled", booking.Reference)
		intro = "Your booking has been marked as cancelled. If this was unexpected or you would like to reschedule for another date, please get in touch with us."
		footer = "We are always happy to help you reschedule for another date."
	default:
		subject = fmt.Sprintf("Booking Status Update · %s — %s", booking.Reference, name)
		heading = fmt.Sprintf("Booking %s status updated to %s", booking.Reference, statusTitle(status))
		intro = fmt.Sprintf("Your booking with %s has been updated. Current details are below.", name)
		footer = "Please contact our team if you have any questions."
	}

	data := emailTemplateData{
		BusinessName: name,
		Subtitle:     businessSubtitle(b),
		BadgeText:    "Status: " + statusTitle(status),
		BadgeBg:      bg,
		BadgeColor:   fg,
		Heading:      heading,
		Intro:        intro,
		Rows:         bookingDetailRows(booking, false),
		Notes:        booking.Notes,
		FooterNote:   footer,
		ContactLine:  businessContactLine(b),
	}
	textBody, htmlBody := renderEmailBodies(data)
	return Message{
		FromName: name,
		FromAddr: fromAddr,
		To:       []string{booking.CustomerEmail},
		ReplyTo:  replyTo,
		Subject:  subject,
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

func buildOwnerBookingDeletedEmail(b model.Business, booking model.Booking, fromAddr string, to []string) Message {
	name := businessDisplayName(b)
	bg, fg := statusStyle("deleted")
	data := emailTemplateData{
		BusinessName: name,
		Subtitle:     businessSubtitle(b),
		BadgeText:    "Booking Deleted",
		BadgeBg:      bg,
		BadgeColor:   fg,
		Heading:      fmt.Sprintf("Booking %s was removed from Admin", booking.Reference),
		Intro:        "This booking record was deleted from the Admin dashboard. Full details are included below for your records.",
		Rows:         bookingDetailRows(booking, true),
		Notes:        booking.Notes,
		ContactLine:  businessContactLine(b),
	}
	textBody, htmlBody := renderEmailBodies(data)
	return Message{
		FromName: name,
		FromAddr: fromAddr,
		To:       to,
		ReplyTo:  booking.CustomerEmail,
		Subject:  fmt.Sprintf("[%s] Booking Deleted · %s (%s)", name, booking.Reference, booking.PackageName),
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

func buildCustomerBookingDeletedEmail(b model.Business, booking model.Booking, fromAddr, replyTo string) Message {
	name := businessDisplayName(b)
	bg, fg := statusStyle("cancelled")
	rows := bookingDetailRows(booking, false)
	rows[4].Value = "Cancelled"
	data := emailTemplateData{
		BusinessName: name,
		Subtitle:     businessSubtitle(b),
		BadgeText:    "Booking Cancelled",
		BadgeBg:      bg,
		BadgeColor:   fg,
		Heading:      fmt.Sprintf("Booking %s has been cancelled", booking.Reference),
		Intro:        fmt.Sprintf("Your booking request with %s has been cancelled by our team. If you would like to reschedule or book another date, please contact us.", name),
		Rows:         rows,
		FooterNote:   "Reply to this email or contact our team and we will gladly assist you.",
		ContactLine:  businessContactLine(b),
	}
	textBody, htmlBody := renderEmailBodies(data)
	return Message{
		FromName: name,
		FromAddr: fromAddr,
		To:       []string{booking.CustomerEmail},
		ReplyTo:  replyTo,
		Subject:  fmt.Sprintf("Booking Cancelled · %s — %s", booking.Reference, name),
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

func buildTestEmail(b model.Business, st Status, fromAddr, to string) Message {
	name := businessDisplayName(b)
	customerMode := "Owner only"
	if st.NotifyCustomer {
		customerMode = "Owner + Customer (when guest email is provided)"
	}
	rows := []kvRow{
		{Label: "Provider", Value: providerDisplayName(st.Provider)},
		{Label: "Authentication", Value: st.AuthMode},
		{Label: "Sender", Value: valueOrFallback(fromAddr, "Authenticated account default")},
		{Label: "Recipient", Value: to},
		{Label: "Delivery Mode", Value: customerMode},
		{Label: "Active Triggers", Value: "New booking requests, status updates, booking deletions"},
	}
	data := emailTemplateData{
		BusinessName: name,
		Subtitle:     businessSubtitle(b),
		BadgeText:    "Connection Verified",
		BadgeBg:      "#d6f0de",
		BadgeColor:   "#124d29",
		Heading:      "Email notifications are working!",
		Intro:        fmt.Sprintf("This is a test email sent from your %s Admin dashboard. Your secure HTTPS email integration is configured and ready.", name),
		Rows:         rows,
		ContactLine:  businessContactLine(b),
	}
	textBody, htmlBody := renderEmailBodies(data)
	return Message{
		FromName: name,
		FromAddr: fromAddr,
		To:       []string{to},
		Subject:  fmt.Sprintf("[%s] Test Email — Booking Notifications Ready", name),
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

func providerDisplayName(provider string) string {
	switch provider {
	case ProviderResend:
		return "Resend (HTTPS API)"
	case ProviderBrevo:
		return "Brevo (HTTPS API)"
	case ProviderGmailAPI:
		return "Gmail API (OAuth2 HTTPS)"
	default:
		return provider
	}
}

func valueOrFallback(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
