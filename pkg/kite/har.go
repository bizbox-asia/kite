package kite

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

func isTextLikeBody(mimeType string, decoded []byte) bool {
	m := strings.ToLower(strings.TrimSpace(mimeType))
	if m == "" {
		return utf8.Valid(decoded)
	}
	return strings.HasPrefix(m, "text/") ||
		strings.Contains(m, "json") ||
		strings.Contains(m, "xml") ||
		strings.Contains(m, "javascript") ||
		strings.Contains(m, "x-www-form-urlencoded")
}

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

// HAROptions configures BuildHAR.
type HAROptions struct {
	IncludeSecrets bool
}

func isSensitiveHARHeader(name string) bool {
	switch strings.ToLower(name) {
	case "authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key":
		return true
	}
	return false
}

func redactHARHeaderMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return m
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if isSensitiveHARHeader(k) {
			out[k] = "[redacted]"
		} else {
			out[k] = RedactSecrets(v)
		}
	}
	return out
}

// BuildHAR serializes captured NetworkEntry items into HAR 1.2 JSON.
func BuildHAR(entries []NetworkEntry, opts ...HAROptions) ([]byte, error) {
	opt := HAROptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	harEntries := make([]harEntry, 0, len(entries))
	for _, e := range entries {
		started := time.Unix(0, 0).UTC()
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
					if !opt.IncludeSecrets {
						v = strings.TrimPrefix(RedactSecrets(k+"="+v), k+"=")
					}
					query = append(query, harNameValue{Name: k, Value: v})
				}
			}
		}
		if query == nil {
			query = []harNameValue{}
		}

		reqHeaders := e.RequestHeaders
		respHeaders := e.ResponseHeaders
		entryURL := e.URL
		if !opt.IncludeSecrets {
			entryURL = RedactSecrets(entryURL)
			reqHeaders = redactHARHeaderMap(reqHeaders)
			respHeaders = redactHARHeaderMap(respHeaders)
		}

		req := harRequest{
			Method:      e.Method,
			URL:         entryURL,
			HTTPVersion: proto,
			Cookies:     []any{},
			Headers:     mapToHARHeaders(reqHeaders),
			QueryString: query,
			HeadersSize: -1,
			BodySize:    len(e.PostData),
		}
		if e.PostData != "" {
			mime := e.PostDataMime
			if mime == "" {
				mime = "application/octet-stream"
			}
			postText := e.PostData
			if !opt.IncludeSecrets {
				postText = RedactSecrets(postText)
			}
			req.PostData = &harPostData{MimeType: mime, Text: postText}
		}

		bodyText := e.Body
		if !opt.IncludeSecrets && bodyText != "" {
			if e.BodyBase64 {
				if decoded, err := base64.StdEncoding.DecodeString(bodyText); err == nil {
					if isTextLikeBody(e.MimeType, decoded) {
						bodyText = base64.StdEncoding.EncodeToString([]byte(RedactSecrets(string(decoded))))
					}
				}
			} else {
				bodyText = RedactSecrets(bodyText)
			}
		}
		content := harContent{
			Size:     len(e.Body),
			MimeType: e.MimeType,
			Text:     bodyText,
		}
		if e.BodyBase64 {
			content.Encoding = "base64"
		}
		if content.Size == 0 && e.EncodedDataLength > 0 {
			content.Size = int(e.EncodedDataLength)
		}

		redirectURL := ""
		for k, v := range e.ResponseHeaders {
			if strings.EqualFold(k, "location") {
				redirectURL = v
				break
			}
		}
		if redirectURL == "" && len(e.Redirects) > 0 {
			redirectURL = e.Redirects[len(e.Redirects)-1].URL
		}
		if redirectURL != "" && !opt.IncludeSecrets {
			redirectURL = RedactSecrets(redirectURL)
		}
		if !opt.IncludeSecrets {
			redirectURL = RedactSecrets(redirectURL)
		}

		resp := harResponse{
			Status:      e.Status,
			StatusText:  e.StatusText,
			HTTPVersion: proto,
			Cookies:     []any{},
			Headers:     mapToHARHeaders(respHeaders),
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
			Creator: harCreator{Name: "Kite", Version: Version},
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
func (b *Browser) ExportHAR(opts ...HAROptions) ([]byte, error) {
	return BuildHAR(b.Network(), opts...)
}

// ExportHAR exports captured network entries for this page as HAR 1.2 JSON.
func (p *Page) ExportHAR(opts ...HAROptions) ([]byte, error) {
	all := p.b.Network()
	filtered := make([]NetworkEntry, 0, len(all))
	for _, e := range all {
		if e.SessionID == "" || e.SessionID == p.SessionID {
			filtered = append(filtered, e)
		}
	}
	return BuildHAR(filtered, opts...)
}
