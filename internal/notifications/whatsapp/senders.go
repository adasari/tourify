package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"boat-tourism/internal/model"
)

const (
	defaultMetaBaseURL   = "https://graph.facebook.com"
	defaultMetaVersion   = "v21.0"
	defaultTwilioBaseURL = "https://api.twilio.com"
	maxWhatsAppBodyRunes = 3800
	maxErrorBodyBytes    = 8 * 1024
)

// Message represents a single outbound WhatsApp message.
type Message struct {
	To             string   // E.164 digits or formatted phone number
	Body           string   // Plain/WhatsApp-markdown text body
	TemplateName   string   // Optional Meta-approved template name (used by MetaCloudSender when set)
	TemplateLang   string   // Optional Meta template language code (default "en")
	TemplateParams []string // Optional positional body parameters for Meta template
}

// Sender delivers a single Message via a configured HTTPS WhatsApp provider.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// NormalizeWhatsAppPhone strips an optional "whatsapp:" prefix, validates phone format,
// and returns clean E.164 digits without a leading "+" (e.g. "919876543210").
func NormalizeWhatsAppPhone(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= len("whatsapp:") && strings.EqualFold(trimmed[:len("whatsapp:")], "whatsapp:") {
		trimmed = strings.TrimSpace(trimmed[len("whatsapp:"):])
	}
	if _, err := model.ValidatePhone(trimmed, "WhatsApp phone number", false); err != nil {
		return "", err
	}
	digits := model.PhoneDigits(trimmed)
	if digits == "" {
		return "", errors.New("WhatsApp phone number is required.")
	}
	return digits, nil
}

// FormatDisplayPhone formats E.164 digits with a leading "+" for UI display and logs.
func FormatDisplayPhone(digits string) string {
	digits = strings.TrimPrefix(strings.TrimSpace(digits), "+")
	if digits == "" {
		return ""
	}
	return "+" + digits
}

func sanitizeWhatsAppBody(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r == '\r' {
			continue
		}
		if r == '\n' || r == '\t' || r >= 32 {
			b.WriteRune(r)
		}
	}
	clean := strings.TrimSpace(b.String())
	runes := []rune(clean)
	if len(runes) > maxWhatsAppBodyRunes {
		clean = string(runes[:maxWhatsAppBodyRunes-3]) + "..."
	}
	return clean
}

func sanitizeTemplateParam(raw string) string {
	// Meta template parameters disallow newlines, tabs, and >4 consecutive spaces.
	replaced := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(raw)
	fields := strings.Fields(replaced)
	clean := strings.Join(fields, " ")
	if clean == "" {
		return "-"
	}
	runes := []rune(clean)
	if len(runes) > 200 {
		return string(runes[:197]) + "..."
	}
	return clean
}

// MetaCloudSender delivers WhatsApp messages via Meta's official Graph API over HTTPS.
type MetaCloudSender struct {
	AccessToken   string
	PhoneNumberID string
	APIVersion    string
	BaseURL       string
	Client        *http.Client
}

func (s *MetaCloudSender) Send(ctx context.Context, msg Message) error {
	token := strings.TrimSpace(s.AccessToken)
	phoneID := strings.TrimSpace(s.PhoneNumberID)
	if token == "" || phoneID == "" {
		return errors.New("Meta WhatsApp Cloud API credentials are not configured.")
	}
	toDigits, err := NormalizeWhatsAppPhone(msg.To)
	if err != nil {
		return fmt.Errorf("invalid WhatsApp recipient: %w", err)
	}

	version := strings.TrimSpace(s.APIVersion)
	if version == "" {
		version = defaultMetaVersion
	}
	baseURL := strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultMetaBaseURL
	}
	endpoint := fmt.Sprintf("%s/%s/%s/messages", baseURL, url.PathEscape(version), url.PathEscape(phoneID))

	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                toDigits,
	}

	if tmplName := strings.TrimSpace(msg.TemplateName); tmplName != "" {
		lang := strings.TrimSpace(msg.TemplateLang)
		if lang == "" {
			lang = "en"
		}
		tmplObj := map[string]any{
			"name":     tmplName,
			"language": map[string]string{"code": lang},
		}
		if len(msg.TemplateParams) > 0 {
			params := make([]map[string]string, 0, len(msg.TemplateParams))
			for _, p := range msg.TemplateParams {
				params = append(params, map[string]string{
					"type": "text",
					"text": sanitizeTemplateParam(p),
				})
			}
			tmplObj["components"] = []map[string]any{
				{
					"type":       "body",
					"parameters": params,
				},
			}
		}
		payload["type"] = "template"
		payload["template"] = tmplObj
	} else {
		bodyText := sanitizeWhatsAppBody(msg.Body)
		if bodyText == "" {
			return errors.New("WhatsApp message body is empty.")
		}
		payload["type"] = "text"
		payload["text"] = map[string]any{
			"preview_url": false,
			"body":        bodyText,
		}
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Meta WhatsApp API request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Meta WhatsApp API error (HTTP %d): %s", resp.StatusCode, parseMetaError(respBody))
	}
	return nil
}

func parseMetaError(body []byte) string {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Error.Message != "" {
		if parsed.Error.Code != 0 {
			return fmt.Sprintf("%s (code %d)", parsed.Error.Message, parsed.Error.Code)
		}
		return parsed.Error.Message
	}
	if text := strings.TrimSpace(string(body)); text != "" {
		if len(text) > 220 {
			text = text[:220] + "..."
		}
		return text
	}
	return "unexpected response from Meta WhatsApp Cloud API"
}

// TwilioSender delivers WhatsApp messages via Twilio's Programmable Messaging REST API over HTTPS.
type TwilioSender struct {
	AccountSID string
	AuthToken  string
	From       string // E.164 number with or without "whatsapp:" prefix
	BaseURL    string
	Client     *http.Client
}

func (s *TwilioSender) Send(ctx context.Context, msg Message) error {
	sid := strings.TrimSpace(s.AccountSID)
	token := strings.TrimSpace(s.AuthToken)
	if sid == "" || token == "" {
		return errors.New("Twilio WhatsApp credentials are not configured.")
	}
	fromDigits, err := NormalizeWhatsAppPhone(s.From)
	if err != nil {
		return fmt.Errorf("invalid Twilio WhatsApp sender number: %w", err)
	}
	toDigits, err := NormalizeWhatsAppPhone(msg.To)
	if err != nil {
		return fmt.Errorf("invalid WhatsApp recipient: %w", err)
	}
	bodyText := sanitizeWhatsAppBody(msg.Body)
	if bodyText == "" {
		return errors.New("WhatsApp message body is empty.")
	}

	baseURL := strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultTwilioBaseURL
	}
	endpoint := fmt.Sprintf("%s/2010-04-01/Accounts/%s/Messages.json", baseURL, url.PathEscape(sid))

	form := url.Values{}
	form.Set("From", "whatsapp:+"+fromDigits)
	form.Set("To", "whatsapp:+"+toDigits)
	form.Set("Body", bodyText)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(sid, token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Twilio WhatsApp API request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Twilio WhatsApp API error (HTTP %d): %s", resp.StatusCode, parseTwilioError(respBody))
	}
	return nil
}

func parseTwilioError(body []byte) string {
	var parsed struct {
		Message string `json:"message"`
		Code    int    `json:"code"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Message != "" {
		if parsed.Code != 0 {
			return fmt.Sprintf("%s (code %d)", parsed.Message, parsed.Code)
		}
		return parsed.Message
	}
	if text := strings.TrimSpace(string(body)); text != "" {
		if len(text) > 220 {
			text = text[:220] + "..."
		}
		return text
	}
	return "unexpected response from Twilio WhatsApp API"
}
