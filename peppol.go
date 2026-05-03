// Package peppol is the Go SDK for the eleata Peppol API.
//
// Defaults: timeout 15s, 3 retries with exponential backoff, max payload 5MB.
package peppol

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	DefaultBaseURL    = "https://api.eleata.io"
	DefaultTimeout    = 15 * time.Second
	DefaultRetries    = 3
	DefaultMaxPayload = 5_000_000
	UserAgent         = "eleata-go/0.1.0"
)

// Format is one of the supported invoice formats.
type Format string

const (
	FormatPeppolBIS3  Format = "peppol-bis-3"
	FormatXRechnung   Format = "xrechnung-2.x"
	FormatFacturX     Format = "factur-x"
	FormatUBL         Format = "ubl"
)

// ValidationError represents a single validation issue.
type ValidationError struct {
	Level    string `json:"level"`
	RuleID   string `json:"rule_id,omitempty"`
	Message  string `json:"message"`
	Location string `json:"location,omitempty"`
}

// ValidationResult is the API response for a sync validation.
type ValidationResult struct {
	Valid      bool              `json:"valid"`
	Format     Format            `json:"format"`
	Errors     []ValidationError `json:"errors"`
	Warnings   []ValidationError `json:"warnings"`
	PublicID   string            `json:"public_id"`
	ReportURL  string            `json:"report_url"`
	DurationMS int               `json:"duration_ms"`
}

// ValidateRequest is the input for sync validation.
type ValidateRequest struct {
	Format Format
	XML    []byte
}

// BatchJob is returned when an async batch is enqueued.
type BatchJob struct {
	JobID      string `json:"job_id"`
	Status     string `json:"status"`
	TotalFiles int    `json:"total_files"`
}

// Client wraps eleata Peppol API.
type Client struct {
	apiKey     string
	baseURL    string
	timeout    time.Duration
	maxRetries int
	maxPayload int
	httpClient *http.Client
}

// Option configures the client.
type Option func(*Client)

// WithBaseURL overrides the API base URL.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = u } }

// WithTimeout overrides the request timeout.
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// WithRetries overrides the retry count.
func WithRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// WithMaxPayload overrides the client-side payload cap.
func WithMaxPayload(n int) Option { return func(c *Client) { c.maxPayload = n } }

// WithHTTPClient injects a custom http.Client (e.g. with logging middleware).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// NewClient creates a configured Client. apiKey is required.
func NewClient(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:     apiKey,
		baseURL:    DefaultBaseURL,
		timeout:    DefaultTimeout,
		maxRetries: DefaultRetries,
		maxPayload: DefaultMaxPayload,
	}
	for _, o := range opts {
		o(c)
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: c.timeout}
	}
	return c
}

// Validate runs a sync validation.
func (c *Client) Validate(ctx context.Context, format Format, xml []byte) (*ValidationResult, error) {
	if c.apiKey == "" {
		return nil, errors.New("apiKey required")
	}
	if len(xml) > c.maxPayload {
		return nil, fmt.Errorf("payload exceeds %d bytes", c.maxPayload)
	}

	q := url.Values{}
	q.Set("format", string(format))
	endpoint := fmt.Sprintf("%s/v1/validate?%s", c.baseURL, q.Encode())

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(xml))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Content-Type", "application/xml")
		req.Header.Set("User-Agent", UserAgent)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			if attempt < c.maxRetries {
				time.Sleep(time.Duration(200*(4<<attempt)) * time.Millisecond)
				continue
			}
			return nil, err
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode >= 500 && attempt < c.maxRetries {
			lastErr = fmt.Errorf("server error %d: %s", resp.StatusCode, string(body))
			time.Sleep(time.Duration(200*(4<<attempt)) * time.Millisecond)
			continue
		}
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
		}

		var out ValidationResult
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, fmt.Errorf("decode response: %w", err)
		}
		return &out, nil
	}
	return nil, lastErr
}

// ValidateBatch enqueues an async batch validation.
func (c *Client) ValidateBatch(ctx context.Context, format Format, files map[string][]byte, webhookURL string) (*BatchJob, error) {
	type fileEntry struct {
		ID  string `json:"id"`
		XML string `json:"xml"`
	}
	encoded := make([]fileEntry, 0, len(files))
	for id, b := range files {
		encoded = append(encoded, fileEntry{ID: id, XML: base64.StdEncoding.EncodeToString(b)})
	}
	payload, err := json.Marshal(map[string]any{
		"format":      format,
		"files":       encoded,
		"webhook_url": webhookURL,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/validate/batch", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", UserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	var out BatchJob
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &out, nil
}
