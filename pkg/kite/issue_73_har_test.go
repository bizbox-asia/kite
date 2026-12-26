package kite

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildHARPreservesBinaryAndRedactsValidUTF8Text(t *testing.T) {
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0xff, 't', 'o', 'k', 'e', 'n', '=', 'x'}
	b64PNG := base64.StdEncoding.EncodeToString(png)
	pdf := []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj token=supersecret")
	b64PDF := base64.StdEncoding.EncodeToString(pdf)
	jsonSecret := []byte(`{"token":"supersecret"}`)
	b64JSON := base64.StdEncoding.EncodeToString(jsonSecret)

	entries := []NetworkEntry{
		{
			ID:         "img",
			Method:     "GET",
			URL:        "https://example.com/img.png",
			Status:     200,
			MimeType:   "image/png",
			BodyBase64: true,
			Body:       b64PNG,
		},
		{
			ID:         "pdf",
			Method:     "GET",
			URL:        "https://example.com/doc.pdf",
			Status:     200,
			MimeType:   "application/pdf",
			BodyBase64: true,
			Body:       b64PDF,
		},
		{
			ID:         "octet",
			Method:     "GET",
			URL:        "https://example.com/data",
			Status:     200,
			MimeType:   "application/octet-stream",
			BodyBase64: true,
			Body:       b64JSON,
		},
		{
			ID:       "txt",
			Method:   "GET",
			URL:      "https://example.com/t?token=supersecret",
			Status:   200,
			MimeType: "text/plain",
			Body:     `{"token":"supersecret"}`,
		},
	}
	raw, err := BuildHAR(entries)
	if err != nil {
		t.Fatalf("BuildHAR: %v", err)
	}
	if strings.Contains(string(raw), "supersecret") {
		t.Fatalf("HAR leaked secret: %s", raw)
	}
	var har struct {
		Log struct {
			Entries []struct {
				Response struct {
					Content struct {
						Text     string `json:"text"`
						Encoding string `json:"encoding"`
					} `json:"content"`
				} `json:"response"`
			} `json:"entries"`
		} `json:"log"`
	}
	if err := json.Unmarshal(raw, &har); err != nil {
		t.Fatalf("unmarshal HAR: %v", err)
	}
	if len(har.Log.Entries) != 4 {
		t.Fatalf("entries = %d, want 4", len(har.Log.Entries))
	}
	// Binary PNG and PDF payloads preserved byte-for-byte.
	if har.Log.Entries[0].Response.Content.Text != b64PNG || har.Log.Entries[0].Response.Content.Encoding != "base64" {
		t.Fatalf("binary PNG body changed: %+v", har.Log.Entries[0].Response.Content)
	}
	if har.Log.Entries[1].Response.Content.Text != b64PDF || har.Log.Entries[1].Response.Content.Encoding != "base64" {
		t.Fatalf("binary PDF body changed: %+v", har.Log.Entries[1].Response.Content)
	}
	// Valid UTF-8 payload under octet-stream MIME is redacted.
	decoded, err := base64.StdEncoding.DecodeString(har.Log.Entries[2].Response.Content.Text)
	if err != nil {
		t.Fatalf("octet-stream body no longer valid base64: %v", err)
	}
	if strings.Contains(string(decoded), "supersecret") || !strings.Contains(string(decoded), "[redacted]") {
		t.Fatalf("octet-stream UTF-8 body not redacted: %s", decoded)
	}
	// Text body redacted.
	if strings.Contains(har.Log.Entries[3].Response.Content.Text, "supersecret") || !strings.Contains(har.Log.Entries[3].Response.Content.Text, "[redacted]") {
		t.Fatalf("text body not redacted: %s", har.Log.Entries[3].Response.Content.Text)
	}
}
