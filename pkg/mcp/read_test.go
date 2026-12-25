package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

var mcpReadFooterRE = regexp.MustCompile(`^\.\[read (\d+)\.\.(\d+) of (\d+) chars; (?:call read with offset=(\d+)|end)\]$`)

func splitMCPReadChunk(t *testing.T, chunk string) (body, footer string, start, end, total, next int, hasMore bool) {
	t.Helper()
	if strings.HasPrefix(chunk, ".[read ") {
		footer = chunk
	} else {
		idx := strings.LastIndex(chunk, "\n.[read ")
		if idx < 0 {
			t.Fatalf("chunk has no footer: %q", chunk)
		}
		body = chunk[:idx]
		footer = chunk[idx+1:]
	}
	m := mcpReadFooterRE.FindStringSubmatch(footer)
	if m == nil {
		t.Fatalf("bad footer %q", footer)
	}
	atoi := func(s string) int {
		n := 0
		for _, r := range s {
			n = n*10 + int(r-'0')
		}
		return n
	}
	start = atoi(m[1])
	end = atoi(m[2])
	total = atoi(m[3])
	if m[4] != "" {
		next = atoi(m[4])
		hasMore = true
	}
	return
}

func TestMCPReadPagination(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/longread"})
	full := callOKText(t, h, 2, "read", map[string]any{})
	var rebuilt strings.Builder
	offset := 0
	chunks := 0
	for {
		chunk := callOKText(t, h, 10+chunks, "read", map[string]any{"offset": offset, "max_chars": 300})
		body, _, start, end, total, next, hasMore := splitMCPReadChunk(t, chunk)
		if start != offset {
			t.Fatalf("chunk %d start=%d want %d", chunks, start, offset)
		}
		if end-start != len([]rune(body)) {
			t.Fatalf("chunk %d body runes=%d, end-start=%d", chunks, len([]rune(body)), end-start)
		}
		if total != len([]rune(full)) {
			t.Fatalf("chunk %d total=%d want %d", chunks, total, len([]rune(full)))
		}
		rebuilt.WriteString(body)
		chunks++
		if !hasMore {
			break
		}
		offset = next
	}
	if chunks <= 1 {
		t.Fatalf("expected multiple chunks, got %d", chunks)
	}
	if rebuilt.String() != full {
		t.Fatalf("reassembled != full: %d vs %d runes", len([]rune(rebuilt.String())), len([]rune(full)))
	}
}

func TestMCPReadAutoSave(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/longread"})
	full := callOKText(t, h, 2, "read", map[string]any{})
	text := callOKText(t, h, 3, "read", map[string]any{"max_inline": 10})
	if !strings.Contains(text, "Saved to") {
		t.Fatalf("auto-save text = %q", text)
	}
	re := regexp.MustCompile(`Saved to (.+?) \(\d+ bytes\)\n\n`)
	m := re.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("cannot parse auto-save text: %q", text)
	}
	path := m[1]
	rel, err := filepath.Rel(root, path)
	if err != nil || !regexp.MustCompile(`^reads/read-\d+\.md$`).MatchString(filepath.ToSlash(rel)) {
		t.Fatalf("auto-save path = %q (rel %q)", path, rel)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != full {
		t.Fatalf("auto-saved file != full read (%d vs %d bytes)", len(data), len(full))
	}
	preview := text[len(m[0]):]
	if !strings.Contains(preview, "Section") || !strings.Contains(preview, ".[read ") {
		t.Fatalf("preview = %q", preview)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("auto-save mode: %v err=%v", st, err)
		}
		if dst, err := os.Stat(filepath.Join(root, "reads")); err != nil || dst.Mode().Perm() != 0o700 {
			t.Errorf("reads dir mode: %v err=%v", dst, err)
		}
	}

	// A threshold above the document size does not auto-save.
	inline := callOKText(t, h, 4, "read", map[string]any{"max_inline": 1 << 20})
	if strings.Contains(inline, "Saved to") {
		t.Fatalf("unexpected auto-save with huge max_inline: %q", inline[:min(80, len(inline))])
	}
}

func TestMCPReadSaveTo(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/longread"})
	full := callOKText(t, h, 2, "read", map[string]any{})
	got := callOKText(t, h, 3, "read", map[string]any{"save_to": "custom/read.md"})
	if !strings.Contains(got, filepath.Join("custom", "read.md")) && !strings.Contains(got, "custom/read.md") {
		t.Fatalf("save_to text = %q", got)
	}
	data, err := os.ReadFile(filepath.Join(root, "custom", "read.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != full {
		t.Fatalf("saved read != full")
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(filepath.Join(root, "custom", "read.md")); st.Mode().Perm() != 0o600 {
			t.Errorf("saved read mode = %o, want 600", st.Mode().Perm())
		}
	}
	callErrorText(t, h, 4, "read", map[string]any{"save_to": "../escape.md"})
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "escape.md")); !os.IsNotExist(err) {
		t.Fatalf("escape file created: %v", err)
	}
	if alive := callOKText(t, h, 5, "evaluate", map[string]any{"script": "1+1"}); alive != "2" {
		t.Fatalf("server not alive: %q", alive)
	}
}

func TestMCPReadPaginationValidation(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/longread"})
	full := callOKText(t, h, 2, "read", map[string]any{})
	total := len([]rune(full))
	for i, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"offset", map[string]any{"offset": -1}, "offset"},
		{"max_chars", map[string]any{"max_chars": -5}, "max_chars"},
		{"max_inline", map[string]any{"max_inline": 0}, "max_inline"},
	} {
		msg := callErrorText(t, h, 10+i, "read", tc.args)
		if !strings.Contains(msg, tc.want) {
			t.Errorf("%s error = %q", tc.name, msg)
		}
	}
	endText := callOKText(t, h, 20, "read", map[string]any{"offset": 999999})
	wantFooter := ".[read " + itoa(total) + ".." + itoa(total) + " of " + itoa(total) + " chars; end]"
	if !strings.Contains(endText, wantFooter) {
		t.Fatalf("offset past end = %q, want footer %q", endText, wantFooter)
	}
	fullAgain := callOKText(t, h, 21, "read", map[string]any{"max_chars": 0})
	if fullAgain != full {
		t.Fatalf("max_chars=0 changed full read")
	}
	msg := callErrorText(t, h, 22, "read", map[string]any{"selector": "#nope"})
	if !strings.Contains(msg, `selector "#nope" not found`) {
		t.Fatalf("missing selector error = %q", msg)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func TestMCPExtractTool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <table>
		    <thead><tr><th>Item</th><th>Qty</th></tr></thead>
		    <tbody><tr><td>Widget</td><td>3</td></tr></tbody>
		  </table>
		  <div class="post"><span class="name">One</span><a href="/1">Go</a></div>
		  <div class="post"><span class="name">Two</span><a href="/2">MCP</a></div>
		</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	tablesOut := callOKText(t, h, 2, "extract", map[string]any{"mode": "tables"})
	var tblRes struct {
		Tables []struct {
			Headers []string   `json:"headers"`
			Rows    [][]string `json:"rows"`
		} `json:"tables"`
	}
	if err := json.Unmarshal([]byte(tablesOut), &tblRes); err != nil {
		t.Fatalf("unmarshal extract tables: %v\n%s", err, tablesOut)
	}
	if len(tblRes.Tables) != 1 || tblRes.Tables[0].Rows[0][0] != "Widget" {
		t.Fatalf("unexpected tables: %+v", tblRes)
	}

	schemaOut := callOKText(t, h, 3, "extract", map[string]any{
		"selector": ".post",
		"fields": map[string]any{
			"name": map[string]any{"selector": ".name"},
			"link": map[string]any{"selector": "a", "attr": "href"},
		},
	})
	var scRes struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal([]byte(schemaOut), &scRes); err != nil {
		t.Fatalf("unmarshal extract schema: %v\n%s", err, schemaOut)
	}
	if len(scRes.Items) != 2 || scRes.Items[1]["link"] != "/2" {
		t.Fatalf("unexpected items: %+v", scRes)
	}

	errMsg := callErrorText(t, h, 4, "extract", map[string]any{})
	if !strings.Contains(errMsg, "extract requires") {
		t.Fatalf("expected validation error, got %q", errMsg)
	}
}
