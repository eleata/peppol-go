package peppol

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNewClientDefaults(t *testing.T) {
	c := NewClient("evk_test")
	if c.baseURL != DefaultBaseURL {
		t.Errorf("expected baseURL %q, got %q", DefaultBaseURL, c.baseURL)
	}
	if c.timeout != DefaultTimeout {
		t.Errorf("expected timeout %v, got %v", DefaultTimeout, c.timeout)
	}
	if c.maxRetries != DefaultRetries {
		t.Errorf("expected retries %d, got %d", DefaultRetries, c.maxRetries)
	}
	if c.maxPayload != DefaultMaxPayload {
		t.Errorf("expected maxPayload %d, got %d", DefaultMaxPayload, c.maxPayload)
	}
}

func TestNewClientOptions(t *testing.T) {
	c := NewClient("k", WithBaseURL("http://x"), WithTimeout(5*time.Second), WithRetries(0), WithMaxPayload(100))
	if c.baseURL != "http://x" {
		t.Errorf("baseURL not applied")
	}
	if c.timeout != 5*time.Second {
		t.Errorf("timeout not applied")
	}
	if c.maxRetries != 0 {
		t.Errorf("retries not applied")
	}
	if c.maxPayload != 100 {
		t.Errorf("maxPayload not applied")
	}
}

func TestValidateRejectsOversizedPayload(t *testing.T) {
	c := NewClient("evk_test", WithMaxPayload(100))
	big := make([]byte, 200)
	_, err := c.Validate(context.Background(), FormatPeppolBIS3, big)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Errorf("expected 'exceeds' error, got %v", err)
	}
}

func TestValidateRequiresAPIKey(t *testing.T) {
	c := NewClient("")
	_, err := c.Validate(context.Background(), FormatUBL, []byte("<x/>"))
	if err == nil || !strings.Contains(err.Error(), "apiKey required") {
		t.Errorf("expected 'apiKey required' error, got %v", err)
	}
}

func TestFormats(t *testing.T) {
	formats := []Format{FormatPeppolBIS3, FormatXRechnung, FormatFacturX, FormatUBL}
	for _, f := range formats {
		if string(f) == "" {
			t.Errorf("empty format")
		}
	}
}
