package masking

import (
	"strings"

	"boat-tourism/internal/model"
)

func MaskName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	words := strings.Fields(trimmed)
	masked := make([]string, 0, len(words))
	for _, w := range words {
		runes := []rune(w)
		maskLen := len(runes) - 1
		if maskLen < 3 {
			maskLen = 3
		}
		if maskLen > 6 {
			maskLen = 6
		}
		masked = append(masked, string(runes[0])+strings.Repeat("*", maskLen))
	}
	return strings.Join(masked, " ")
}

func MaskEmail(email string) string {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return ""
	}
	at := strings.IndexByte(trimmed, '@')
	if at == -1 {
		runes := []rune(trimmed)
		return string(runes[0]) + "***"
	}
	local := []rune(trimmed[:at])
	domain := trimmed[at+1:]
	localFirst := "*"
	if len(local) > 0 {
		localFirst = string(local[0])
	}
	maskedLocal := localFirst + "***"
	dot := strings.LastIndexByte(domain, '.')
	if dot <= 0 {
		return maskedLocal + "@***"
	}
	host := []rune(domain[:dot])
	tld := domain[dot:]
	hostFirst := "*"
	if len(host) > 0 {
		hostFirst = string(host[0])
	}
	return maskedLocal + "@" + hostFirst + "***" + tld
}

func MaskPhone(phone string) string {
	trimmed := strings.TrimSpace(phone)
	if trimmed == "" {
		return ""
	}
	digits := model.PhoneDigits(trimmed)
	if len(digits) < 4 {
		return "****"
	}
	last4 := digits[len(digits)-4:]
	if strings.HasPrefix(trimmed, "+") && len(digits) >= 10 {
		codeLen := 2
		if len(digits) > 10 {
			codeLen = len(digits) - 10
			if codeLen > 3 {
				codeLen = 3
			}
		}
		return "+" + digits[:codeLen] + " ******" + last4
	}
	return "******" + last4
}

func FormatBookingForAdmin(b model.Booking, reveal bool) model.AdminBookingView {
	name := MaskName(b.CustomerName)
	phone := MaskPhone(b.CustomerPhone)
	email := MaskEmail(b.CustomerEmail)
	if reveal {
		name = b.CustomerName
		phone = b.CustomerPhone
		email = b.CustomerEmail
	}
	var activities []model.BookingActivity
	if b.Activities != nil {
		activities = make([]model.BookingActivity, len(b.Activities))
		copy(activities, b.Activities)
	}
	return model.AdminBookingView{
		ID:              b.ID,
		Reference:       b.Reference,
		CustomerName:    name,
		CustomerPhone:   phone,
		CustomerEmail:   email,
		PackageID:       b.PackageID,
		PackageName:     b.PackageName,
		TravelDate:      b.TravelDate,
		Guests:          b.Guests,
		Notes:           b.Notes,
		Status:          b.Status,
		CreatedAt:       b.CreatedAt,
		Masked:          !reveal,
		AdminNoteCount:  b.AdminNoteCount,
		LatestAdminNote: b.LatestAdminNote,
		Activities:      activities,
	}
}
