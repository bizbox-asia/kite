package kite

import (
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"time"
)

type harDocument struct {
	Log harLog `json:"log"`
}

type harLog struct {
	Version string     `json:"version"`
	Creator harCreator `json:"creator"`
	Entries []harEntry `json:"entries"`
}

type harCreator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type harEntry struct {
	StartedDateTime string      `json:"startedDateTime"`
	Time            float64     `json:"time"`
	Request         harRequest  `json:"request"`
	Response        harResponse `json:"response"`
	Cache           struct{}    `json:"cache"`
	Timings         harTimings  `json:"timings"`
	ServerIPAddress string      `json:"serverIPAddress,omitempty"`
}

type harNameValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type harPostData struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

type harRequest struct {
	Method      string         `json:"method"`
	URL         string         `json:"url"`
	HTTPVersion string         `json:"httpVersion"`
	Cookies     []any          `json:"cookies"`
	Headers     []harNameValue `json:"headers"`
	QueryString []harNameValue `json:"queryString"`
	PostData    *harPostData   `json:"postData,omitempty"`
	HeadersSize int            `json:"headersSize"`
	BodySize    int            `json:"bodySize"`
}

type harContent struct {
	Size     int    `json:"size"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text,omitempty"`
	Encoding string `json:"encoding,omitempty"`
}

type harResponse struct {
	Status      int            `json:"status"`
	StatusText  string         `json:"statusText"`
	HTTPVersion string         `json:"httpVersion"`
	Cookies     []any          `json:"cookies"`
	Headers     []harNameValue `json:"headers"`
	Content     harContent     `json:"content"`
	RedirectURL string         `json:"redirectURL"`
	HeadersSize int            `json:"headersSize"`
	BodySize    int            `json:"bodySize"`
}

type harTimings struct {
	Blocked float64 `json:"blocked"`
	DNS     float64 `json:"dns"`
	Connect float64 `json:"connect"`
	Send    float64 `json:"send"`
	Wait    float64 `json:"wait"`
	Receive float64 `json:"receive"`
	SSL     float64 `json:"ssl"`
}

// BuildHAR serializes captured NetworkEntry items into HAR 1.2 JSON.
// Headers are emitted raw (unredacted) for local debugging.
func BuildHAR(entries []NetworkEntry) ([]byte, error) {
	harEntries := make([]harEntry, 0, len(entries))
	for _, e := range entries {
		started := time.Now().UTC()
		if e.WallTime > 0 {
			sec := int64(e.WallTime)
			nsec := int64((e.WallTime - float64(sec)) * 1e9)
			started = time.Unix(sec, nsec).UTC()
		}
		proto := e.Protocol
		if proto == "" {
			proto = "http/1.1"
		}
		var query []harNameValue
		if u, err := url.Parse(e.URL); err == nil {
			q := u.Query()
			keys := make([]string, 0, len(q))
			for k := range q {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				for _, v := range q[k] {
					query = append(query, harNameValue{Name: k, Value: v})
				}
			}
		}
		if query == nil {
			query = []harNameValue{}
		}

		req := harRequest{
			Method:      e.Method,
			URL:         e.URL,
			HTTPVersion: proto,
			Cookies:     []any{},
			Headers:     mapToHARHeaders(e.RequestHeaders),
			QueryString: query,
			HeadersSize: -1,
			BodySize:    len(e.PostData),
		}
		if e.PostData != "" {
			mime := e.PostDataMime
			if mime == "" {
				mime = "application/octet-stream"
			}
			req.PostData = &harPostData{MimeType: mime, Text: e.PostData}
		}

		content := harContent{
			Size:     len(e.Body),
			MimeType: e.MimeType,
			Text:     e.Body,
		}
		if e.BodyBase64 {
			content.Encoding = "base64"
		}
		if content.Size == 0 && e.EncodedDataLength > 0 {
			content.Size = int(e.EncodedDataLength)
		}

		redirectURL := ""
		if len(e.Redirects) > 0 {
			redirectURL = e.URL
		}

		resp := harResponse{
			Status:      e.Status,
			StatusText:  e.StatusText,
			HTTPVersion: proto,
			Cookies:     []any{},
			Headers:     mapToHARHeaders(e.ResponseHeaders),
			Content:     content,
			RedirectURL: redirectURL,
			HeadersSize: -1,
			BodySize:    int(e.EncodedDataLength),
		}

		timings := harTimings{
			Blocked: -1, DNS: -1, Connect: -1, Send: -1, Wait: -1, Receive: -1, SSL: -1,
		}
		if e.Timings != nil {
			if e.Timings.DNSEnd > e.Timings.DNSStart && e.Timings.DNSStart >= 0 {
				timings.DNS = e.Timings.DNSEnd - e.Timings.DNSStart
			}
			if e.Timings.ConnectEnd > e.Timings.ConnectStart && e.Timings.ConnectStart >= 0 {
				timings.Connect = e.Timings.ConnectEnd - e.Timings.ConnectStart
			}
			if e.Timings.SSLEnd > e.Timings.SSLStart && e.Timings.SSLStart >= 0 {
				timings.SSL = e.Timings.SSLEnd - e.Timings.SSLStart
			}
			if e.Timings.SendEnd > e.Timings.SendStart && e.Timings.SendStart >= 0 {
				timings.Send = e.Timings.SendEnd - e.Timings.SendStart
			}
			if e.Timings.WaitMs >= 0 {
				timings.Wait = e.Timings.WaitMs
			}
		}

		harEntries = append(harEntries, harEntry{
			StartedDateTime: started.Format(time.RFC3339Nano),
			Time:            e.DurationMs,
			Request:         req,
			Response:        resp,
			Timings:         timings,
			ServerIPAddress: e.RemoteIP,
		})
	}

	doc := harDocument{
		Log: harLog{
			Version: "1.2",
			Creator: harCreator{Name: "Kite", Version: "0.1.0"},
			Entries: harEntries,
		},
	}
	return json.MarshalIndent(doc, "", "  ")
}

func mapToHARHeaders(m map[string]string) []harNameValue {
	if len(m) == 0 {
		return []harNameValue{}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return strings.ToLower(keys[i]) < strings.ToLower(keys[j])
	})
	out := make([]harNameValue, 0, len(keys))
	for _, k := range keys {
		out = append(out, harNameValue{Name: k, Value: m[k]})
	}
	return out
}

// ExportHAR exports all captured network entries as HAR 1.2 JSON.
func (b *Browser) ExportHAR() ([]byte, error) {
	return BuildHAR(b.Network())
}

// ExportHAR exports captured network entries for this page as HAR 1.2 JSON.
func (p *Page) ExportHAR() ([]byte, error) {
	all := p.b.Network()
	filtered := make([]NetworkEntry, 0, len(all))
	for _, e := range all {
		if e.SessionID == "" || e.SessionID == p.SessionID {
			filtered = append(filtered, e)
		}
	}
	return BuildHAR(filtered)
}
