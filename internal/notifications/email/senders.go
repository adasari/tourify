package email

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"time"

	"boat-tourism/internal/model"
)

const (
	ProviderResend   = "resend"
	ProviderBrevo    = "brevo"
	ProviderGmailAPI = "gmail_api"

	defaultResendEndpoint     = "https://api.resend.com/emails"
	defaultBrevoEndpoint      = "https://api.brevo.com/v3/smtp/email"
	defaultGmailTokenEndpoint = "https://oauth2.googleapis.com/token"
	defaultGmailSendEndpoint  = "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"

	maxErrorBodyBytes = 8 * 1024
)

type Message struct {
	FromName string
	FromAddr string
	To       []string
	ReplyTo  string
	Subject  string
	TextBody string
	HTMLBody string
}

type Sender interface {
	Send(ctx context.Context, msg Message) error
}

func sanitizeHeader(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\x00", "")
	return strings.TrimSpace(s)
}

func formatDisplayAddress(name, addr string) string {
	cleanAddr := sanitizeHeader(addr)
	cleanName := sanitizeHeader(name)
	if cleanAddr == "" {
		return ""
	}
	if cleanName == "" {
		return cleanAddr
	}
	return (&mail.Address{Name: cleanName, Address: cleanAddr}).String()
}

func parseRecipients(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	})
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		clean, err := model.ValidateEmail(sanitizeHeader(p), "Email address", true)
		if err != nil || clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, clean)
	}
	return out
}

func cleanMessageRecipients(to []string) ([]string, error) {
	seen := make(map[string]bool, len(to))
	out := make([]string, 0, len(to))
	for _, addr := range to {
		clean, err := model.ValidateEmail(sanitizeHeader(addr), "Recipient email", false)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, clean)
	}
	if len(out) == 0 {
		return nil, errors.New("at least one recipient email address is required")
	}
	return out, nil
}

func extractAPIError(body []byte) string {
	var parsed struct {
		Message string `json:"message"`
		Error   any    `json:"error"`
		Code    string `json:"code"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		if msg := strings.TrimSpace(parsed.Message); msg != "" {
			return msg
		}
		switch v := parsed.Error.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		case map[string]any:
			if m, ok := v["message"].(string); ok && strings.TrimSpace(m) != "" {
				return strings.TrimSpace(m)
			}
		}
		if code := strings.TrimSpace(parsed.Code); code != "" {
			return code
		}
	}
	text := strings.TrimSpace(string(body))
	if len(text) > 200 {
		text = text[:200] + "..."
	}
	return text
}

/* ==================== Resend HTTPS API Sender ==================== */

type ResendSender struct {
	APIKey   string
	Endpoint string
	Client   *http.Client
}

func (s *ResendSender) Send(ctx context.Context, msg Message) error {
	if strings.TrimSpace(s.APIKey) == "" {
		return errors.New("resend EMAIL_API_KEY is not configured")
	}
	fromAddr := sanitizeHeader(msg.FromAddr)
	if fromAddr == "" {
		return errors.New("sender email (EMAIL_FROM) is required for Resend")
	}
	to, err := cleanMessageRecipients(msg.To)
	if err != nil {
		return err
	}

	payload := map[string]any{
		"from":    formatDisplayAddress(msg.FromName, fromAddr),
		"to":      to,
		"subject": sanitizeHeader(msg.Subject),
		"text":    msg.TextBody,
		"html":    msg.HTMLBody,
	}
	if replyTo := sanitizeHeader(msg.ReplyTo); replyTo != "" {
		if valid, err := model.ValidateEmail(replyTo, "Reply-To", true); err == nil && valid != "" {
			payload["reply_to"] = valid
		}
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := strings.TrimSpace(s.Endpoint)
	if endpoint == "" {
		endpoint = defaultResendEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(s.APIKey))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("resend request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := extractAPIError(respBody)
		if detail != "" {
			return fmt.Errorf("resend API error (%d): %s", resp.StatusCode, detail)
		}
		return fmt.Errorf("resend API error (%d)", resp.StatusCode)
	}
	return nil
}

/* ==================== Brevo HTTPS API Sender ==================== */

type BrevoSender struct {
	APIKey   string
	Endpoint string
	Client   *http.Client
}

func (s *BrevoSender) Send(ctx context.Context, msg Message) error {
	if strings.TrimSpace(s.APIKey) == "" {
		return errors.New("brevo EMAIL_API_KEY is not configured")
	}
	fromAddr, err := model.ValidateEmail(sanitizeHeader(msg.FromAddr), "Sender email", false)
	if err != nil {
		return errors.New("valid sender email (EMAIL_FROM or Contact email) is required for Brevo")
	}
	to, err := cleanMessageRecipients(msg.To)
	if err != nil {
		return err
	}

	toList := make([]map[string]string, 0, len(to))
	for _, addr := range to {
		toList = append(toList, map[string]string{"email": addr})
	}
	sender := map[string]string{"email": fromAddr}
	if name := sanitizeHeader(msg.FromName); name != "" {
		sender["name"] = name
	}

	payload := map[string]any{
		"sender":      sender,
		"to":          toList,
		"subject":     sanitizeHeader(msg.Subject),
		"textContent": msg.TextBody,
		"htmlContent": msg.HTMLBody,
	}
	if replyTo := sanitizeHeader(msg.ReplyTo); replyTo != "" {
		if valid, err := model.ValidateEmail(replyTo, "Reply-To", true); err == nil && valid != "" {
			payload["replyTo"] = map[string]string{"email": valid}
		}
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := strings.TrimSpace(s.Endpoint)
	if endpoint == "" {
		endpoint = defaultBrevoEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", strings.TrimSpace(s.APIKey))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("brevo request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := extractAPIError(respBody)
		if detail != "" {
			return fmt.Errorf("brevo API error (%d): %s", resp.StatusCode, detail)
		}
		return fmt.Errorf("brevo API error (%d)", resp.StatusCode)
	}
	return nil
}

/* ==================== Gmail OAuth2 HTTPS API Sender ==================== */

type GmailAPISender struct {
	ClientID      string
	ClientSecret  string
	RefreshToken  string
	TokenEndpoint string
	SendEndpoint  string
	Client        *http.Client
	Now           func() time.Time

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

func (s *GmailAPISender) currentTime() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *GmailAPISender) httpClient() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (s *GmailAPISender) getAccessToken(ctx context.Context, forceRefresh bool) (string, error) {
	if strings.TrimSpace(s.ClientID) == "" || strings.TrimSpace(s.ClientSecret) == "" || strings.TrimSpace(s.RefreshToken) == "" {
		return "", errors.New("Gmail OAuth2 credentials (GMAIL_CLIENT_ID, GMAIL_CLIENT_SECRET, GMAIL_REFRESH_TOKEN) are incomplete")
	}

	s.mu.Lock()
	if !forceRefresh && s.accessToken != "" && s.currentTime().Before(s.tokenExpiry.Add(-60*time.Second)) {
		tok := s.accessToken
		s.mu.Unlock()
		return tok, nil
	}
	s.mu.Unlock()

	form := url.Values{}
	form.Set("client_id", strings.TrimSpace(s.ClientID))
	form.Set("client_secret", strings.TrimSpace(s.ClientSecret))
	form.Set("refresh_token", strings.TrimSpace(s.RefreshToken))
	form.Set("grant_type", "refresh_token")

	tokenURL := strings.TrimSpace(s.TokenEndpoint)
	if tokenURL == "" {
		tokenURL = defaultGmailTokenEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("gmail oauth token request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := extractAPIError(body)
		if detail != "" {
			return "", fmt.Errorf("gmail oauth token error (%d): %s", resp.StatusCode, detail)
		}
		return "", fmt.Errorf("gmail oauth token error (%d)", resp.StatusCode)
	}

	var tokResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokResp); err != nil || strings.TrimSpace(tokResp.AccessToken) == "" {
		return "", errors.New("gmail oauth response missing access_token")
	}
	ttl := time.Duration(tokResp.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 55 * time.Minute
	}

	s.mu.Lock()
	s.accessToken = tokResp.AccessToken
	s.tokenExpiry = s.currentTime().Add(ttl)
	s.mu.Unlock()

	return tokResp.AccessToken, nil
}

func (s *GmailAPISender) Send(ctx context.Context, msg Message) error {
	mimeBytes, err := buildMIMEMessage(msg)
	if err != nil {
		return err
	}

	encoded := base64.RawURLEncoding.EncodeToString(mimeBytes)
	payloadBytes, err := json.Marshal(map[string]string{"raw": encoded})
	if err != nil {
		return err
	}

	for attempt := 0; attempt < 2; attempt++ {
		tok, err := s.getAccessToken(ctx, attempt > 0)
		if err != nil {
			return err
		}

		sendURL := strings.TrimSpace(s.SendEndpoint)
		if sendURL == "" {
			sendURL = defaultGmailSendEndpoint
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, sendURL, bytes.NewReader(payloadBytes))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")

		resp, err := s.httpClient().Do(req)
		if err != nil {
			return fmt.Errorf("gmail api send failed: %w", err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			s.mu.Lock()
			s.accessToken = ""
			s.tokenExpiry = time.Time{}
			s.mu.Unlock()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			detail := extractAPIError(body)
			if detail != "" {
				return fmt.Errorf("gmail api error (%d): %s", resp.StatusCode, detail)
			}
			return fmt.Errorf("gmail api error (%d)", resp.StatusCode)
		}
		return nil
	}
	return errors.New("gmail api send failed after token refresh")
}

func buildMIMEMessage(msg Message) ([]byte, error) {
	to, err := cleanMessageRecipients(msg.To)
	if err != nil {
		return nil, err
	}
	randBytes := make([]byte, 12)
	_, _ = rand.Read(randBytes)
	boundary := "=_boat_tourism_" + hex.EncodeToString(randBytes)

	var b bytes.Buffer
	writeHeader := func(key, val string) {
		fmt.Fprintf(&b, "%s: %s\r\n", key, val)
	}

	if from := formatDisplayAddress(msg.FromName, msg.FromAddr); from != "" {
		writeHeader("From", from)
	}
	writeHeader("To", strings.Join(to, ", "))
	if replyTo := sanitizeHeader(msg.ReplyTo); replyTo != "" {
		if valid, err := model.ValidateEmail(replyTo, "Reply-To", true); err == nil && valid != "" {
			writeHeader("Reply-To", valid)
		}
	}
	writeHeader("Subject", mime.QEncoding.Encode("utf-8", sanitizeHeader(msg.Subject)))
	writeHeader("Date", time.Now().UTC().Format(time.RFC1123Z))
	writeHeader("MIME-Version", "1.0")
	writeHeader("Content-Type", fmt.Sprintf(`multipart/alternative; boundary="%s"`, boundary))
	b.WriteString("\r\n")

	// Plain text part
	fmt.Fprintf(&b, "--%s\r\n", boundary)
	b.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	writeBase64Lines(&b, []byte(msg.TextBody))

	// HTML part
	if strings.TrimSpace(msg.HTMLBody) != "" {
		fmt.Fprintf(&b, "--%s\r\n", boundary)
		b.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
		b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64Lines(&b, []byte(msg.HTMLBody))
	}

	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes(), nil
}

func writeBase64Lines(w *bytes.Buffer, data []byte) {
	encoded := base64.StdEncoding.EncodeToString(data)
	for len(encoded) > 76 {
		w.WriteString(encoded[:76])
		w.WriteString("\r\n")
		encoded = encoded[76:]
	}
	if len(encoded) > 0 {
		w.WriteString(encoded)
		w.WriteString("\r\n")
	}
}
