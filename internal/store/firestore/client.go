package firestore

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const datastoreScope = "https://www.googleapis.com/auth/datastore"

type fsValue struct {
	StringValue  *string `json:"stringValue,omitempty"`
	IntegerValue *string `json:"integerValue,omitempty"`
	BooleanValue *bool   `json:"booleanValue,omitempty"`
}

func fsString(v string) fsValue {
	return fsValue{StringValue: &v}
}

func fsInt(v int64) fsValue {
	s := fmt.Sprintf("%d", v)
	return fsValue{IntegerValue: &s}
}

func fsBool(v bool) fsValue {
	return fsValue{BooleanValue: &v}
}

func getFieldString(fields map[string]fsValue, key string) string {
	v, ok := fields[key]
	if !ok || v.StringValue == nil {
		return ""
	}
	return *v.StringValue
}

type fsDocument struct {
	Name   string             `json:"name,omitempty"`
	Fields map[string]fsValue `json:"fields"`
}

type fsListResponse struct {
	Documents     []fsDocument `json:"documents"`
	NextPageToken string       `json:"nextPageToken"`
}

type restClient struct {
	baseURL    string
	httpClient *http.Client
	timeout    time.Duration
	creds      parsedCredentials

	tokMu     sync.Mutex
	tokValue  string
	tokExpiry time.Time
}

func newRESTClient(props Props) *restClient {
	hc := props.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: props.Timeout}
	}
	base := fmt.Sprintf(
		"%s/v1/projects/%s/databases/%s/documents",
		strings.TrimRight(props.Endpoint, "/"),
		url.PathEscape(props.ProjectID),
		url.PathEscape(props.DatabaseID),
	)
	return &restClient{
		baseURL:    base,
		httpClient: hc,
		timeout:    props.Timeout,
		creds:      props.resolvedCreds,
	}
}

func (c *restClient) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), c.timeout)
}

func (c *restClient) bearerToken(ctx context.Context) (string, error) {
	switch c.creds.Mode {
	case "emulator", "":
		return "", nil
	case "bearer_token":
		return c.creds.AccessToken, nil
	case "service_account":
		c.tokMu.Lock()
		defer c.tokMu.Unlock()
		if c.tokValue != "" && time.Now().Before(c.tokExpiry.Add(-60*time.Second)) {
			return c.tokValue, nil
		}
		tok, expiresIn, err := c.exchangeServiceAccountJWT(ctx)
		if err != nil {
			return "", err
		}
		c.tokValue = tok
		c.tokExpiry = time.Now().Add(time.Duration(expiresIn) * time.Second)
		return tok, nil
	default:
		return "", fmt.Errorf("unsupported firestore auth mode %q", c.creds.Mode)
	}
}

func (c *restClient) exchangeServiceAccountJWT(ctx context.Context) (string, int, error) {
	now := time.Now().UTC().Unix()
	headerJSON, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claimsJSON, _ := json.Marshal(map[string]any{
		"iss":   c.creds.ClientEmail,
		"scope": datastoreScope,
		"aud":   c.creds.TokenURI,
		"iat":   now,
		"exp":   now + 3600,
	})
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.creds.PrivateKey, crypto.SHA256, sum[:])
	if err != nil {
		return "", 0, fmt.Errorf("sign oauth2 assertion: %w", err)
	}
	assertion := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)

	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.creds.TokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("request google oauth2 token: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", 0, fmt.Errorf("google oauth2 token exchange failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", 0, fmt.Errorf("decode google oauth2 token response: %w", err)
	}
	if strings.TrimSpace(tokenResp.AccessToken) == "" {
		return "", 0, errors.New("google oauth2 token response returned empty access_token")
	}
	if tokenResp.ExpiresIn <= 0 {
		tokenResp.ExpiresIn = 3600
	}
	return tokenResp.AccessToken, tokenResp.ExpiresIn, nil
}

func (c *restClient) doRequest(ctx context.Context, method, fullURL string, payload any) (int, []byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	tok, err := c.bearerToken(ctx)
	if err != nil {
		return 0, nil, err
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, respBody, nil
}

func (c *restClient) docURL(collection, docID string) string {
	return fmt.Sprintf("%s/%s/%s", c.baseURL, url.PathEscape(collection), url.PathEscape(docID))
}

func (c *restClient) ping(ctx context.Context, metaCollection string) error {
	status, body, err := c.doRequest(ctx, http.MethodGet, c.docURL(metaCollection, "settings"), nil)
	if err != nil {
		return err
	}
	if status == http.StatusOK || status == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("firestore ping failed (HTTP %d): %s", status, strings.TrimSpace(string(body)))
}

func (c *restClient) getDoc(ctx context.Context, collection, docID string) (*fsDocument, bool, error) {
	status, body, err := c.doRequest(ctx, http.MethodGet, c.docURL(collection, docID), nil)
	if err != nil {
		return nil, false, err
	}
	if status == http.StatusNotFound {
		return nil, false, nil
	}
	if status < 200 || status >= 300 {
		return nil, false, fmt.Errorf("firestore GET %s/%s failed (HTTP %d): %s", collection, docID, status, strings.TrimSpace(string(body)))
	}
	var doc fsDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, false, fmt.Errorf("decode firestore document %s/%s: %w", collection, docID, err)
	}
	return &doc, true, nil
}

func (c *restClient) setDoc(ctx context.Context, collection, docID string, fields map[string]fsValue) error {
	doc := fsDocument{Fields: fields}
	status, body, err := c.doRequest(ctx, http.MethodPatch, c.docURL(collection, docID), doc)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("firestore PATCH %s/%s failed (HTTP %d): %s", collection, docID, status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *restClient) deleteDoc(ctx context.Context, collection, docID string) error {
	status, body, err := c.doRequest(ctx, http.MethodDelete, c.docURL(collection, docID), nil)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound || (status >= 200 && status < 300) {
		return nil
	}
	return fmt.Errorf("firestore DELETE %s/%s failed (HTTP %d): %s", collection, docID, status, strings.TrimSpace(string(body)))
}

func (c *restClient) listDocs(ctx context.Context, collection string) ([]fsDocument, error) {
	docs := make([]fsDocument, 0)
	pageToken := ""
	for {
		u := fmt.Sprintf("%s/%s?pageSize=1000", c.baseURL, url.PathEscape(collection))
		if pageToken != "" {
			u += "&pageToken=" + url.QueryEscape(pageToken)
		}
		status, body, err := c.doRequest(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		if status == http.StatusNotFound {
			return docs, nil
		}
		if status < 200 || status >= 300 {
			return nil, fmt.Errorf("firestore LIST %s failed (HTTP %d): %s", collection, status, strings.TrimSpace(string(body)))
		}
		var resp fsListResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("decode firestore list %s: %w", collection, err)
		}
		docs = append(docs, resp.Documents...)
		if resp.NextPageToken == "" {
			break
		}
		pageToken = resp.NextPageToken
	}
	return docs, nil
}
