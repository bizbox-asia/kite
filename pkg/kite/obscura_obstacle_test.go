package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

const obstacleDir = "testdata/obscura-obstacle"

type obstacleStage struct {
	Name           string   `json:"name"`
	File           string   `json:"file"`
	Category       string   `json:"category"`
	Type           string   `json:"type"`
	Mode           string   `json:"mode"`
	Check          string   `json:"check"`
	Expect         string   `json:"expect"`
	ExpectContains []string `json:"expect_contains"`
	ExpectExcludes []string `json:"expect_excludes"`
	Desc           string   `json:"desc"`
}

type obstacleManifest struct {
	WaitSecs    int             `json:"wait_secs"`
	TimeoutSecs int             `json:"timeout_secs"`
	Warmup      int             `json:"warmup"`
	Runs        int             `json:"runs"`
	Stages      []obstacleStage `json:"stages"`
}

type obstacleStageResult struct {
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Type     string  `json:"type"`
	Pass     bool    `json:"pass"`
	MinMs    float64 `json:"min_ms"`
	MedianMs float64 `json:"median_ms"`
	Detail   string  `json:"detail"`
}

type obstacleReport struct {
	Engine         string                `json:"engine"`
	NavigateSettle bool                  `json:"navigate_settle"`
	Runs           int                   `json:"runs"`
	Warmup         int                   `json:"warmup"`
	Stages         int                   `json:"stages"`
	Passed         int                   `json:"passed"`
	Results        []obstacleStageResult `json:"results"`
}

func loadObstacleManifest(t *testing.T) obstacleManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(obstacleDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m obstacleManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func newObstacleServer(t *testing.T) string {
	t.Helper()
	root := obstacleDir
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/")
		clean := filepath.Clean(filepath.FromSlash(rel))
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(filepath.Join(root, clean))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch strings.ToLower(filepath.Ext(clean)) {
		case ".html":
			// No charset parameter: the Shift_JIS fixture relies on meta sniffing.
			w.Header().Set("Content-Type", "text/html")
		case ".js":
			w.Header().Set("Content-Type", "text/javascript")
		case ".json":
			w.Header().Set("Content-Type", "application/json")
		case ".css":
			w.Header().Set("Content-Type", "text/css")
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func kiteObstacleDump(ctx context.Context, p *Page, st obstacleStage) (string, error) {
	switch st.Mode {
	case "html":
		return p.GetHTML(ctx, "")
	case "markdown":
		return p.Read(ctx)
	case "links":
		v, err := p.Eval(ctx, `Array.from(document.querySelectorAll('a[href]')).map(a => a.href).join('\n')`)
		if err != nil {
			return "", err
		}
		return v.String(), nil
	case "text":
		// Kite has no readability-only text dump; Page.Read is the closest
		// extraction API and is what this harness compares.
		return p.Read(ctx)
	default:
		return "", fmt.Errorf("unknown dump mode %q", st.Mode)
	}
}

func checkObstacleDump(st obstacleStage, out string) (bool, string) {
	var missing, unexpected []string
	for _, want := range st.ExpectContains {
		if !strings.Contains(out, want) {
			missing = append(missing, want)
		}
	}
	for _, bad := range st.ExpectExcludes {
		if strings.Contains(out, bad) {
			unexpected = append(unexpected, bad)
		}
	}
	if len(missing) > 0 {
		return false, fmt.Sprintf("missing %q", missing)
	}
	if len(unexpected) > 0 {
		return false, fmt.Sprintf("should not contain %q", unexpected)
	}
	return true, st.Desc
}

func runObstacleStageOnce(ctx context.Context, p *Page, base string, st obstacleStage, wait time.Duration) (bool, string, float64) {
	start := time.Now()
	elapsed := func() float64 { return float64(time.Since(start).Microseconds()) / 1000.0 }
	if err := p.Navigate(ctx, base+"/"+st.File); err != nil {
		return false, "navigate: " + err.Error(), elapsed()
	}
	if st.Type == "dump" {
		out, err := kiteObstacleDump(ctx, p, st)
		if err != nil {
			return false, "dump: " + err.Error(), elapsed()
		}
		pass, detail := checkObstacleDump(st, out)
		return pass, detail, elapsed()
	}
	deadline := time.Now().Add(wait)
	lastGot := ""
	lastErr := ""
	for {
		v, err := p.Eval(ctx, st.Check)
		if err == nil {
			raw := v.String()
			var got string
			if jsonErr := json.Unmarshal([]byte(raw), &got); jsonErr != nil {
				got = raw
			}
			lastGot = got
			if got == st.Expect {
				return true, st.Desc, elapsed()
			}
		} else {
			lastErr = err.Error()
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err().Error(), elapsed()
		case <-time.After(20 * time.Millisecond):
		}
	}
	if lastErr != "" && lastGot == "" {
		return false, "eval error: " + lastErr, elapsed()
	}
	return false, fmt.Sprintf("expected %q, got %q", st.Expect, lastGot), elapsed()
}

func medianFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func minFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	m := vals[0]
	for _, v := range vals[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

func TestObscuraObstacleCourseManifest(t *testing.T) {
	m := loadObstacleManifest(t)
	if len(m.Stages) != 33 {
		t.Fatalf("manifest has %d stages, want 33", len(m.Stages))
	}
	if m.Runs != 5 || m.Warmup != 1 {
		t.Fatalf("manifest runs=%d warmup=%d, want 5/1", m.Runs, m.Warmup)
	}
}

func TestObscuraObstacleCourse(t *testing.T) {
	m := loadObstacleManifest(t)
	if os.Getenv("KITE_OBSTACLE") != "1" {
		t.Skip("set KITE_OBSTACLE=1 to run the 33-stage Obscura obstacle course against Kite")
	}
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	runs := m.Runs
	if raw := os.Getenv("KITE_OBSTACLE_RUNS"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			runs = n
		}
	}
	warmup := m.Warmup
	if raw := os.Getenv("KITE_OBSTACLE_WARMUP"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			warmup = n
		}
	}
	strict := os.Getenv("KITE_OBSTACLE_STRICT") == "1"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	settle := os.Getenv("KITE_OBSTACLE_SETTLE") != "0"
	var b *Browser
	var err error
	if cdpEndpoint := os.Getenv("KITE_OBSTACLE_CDP"); cdpEndpoint != "" {
		b, err = Connect(ctx, cdpEndpoint)
		if err == nil {
			b.SetNavigateSettle(settle)
		}
	} else {
		b, err = Launch(ctx,
			WithHeadless(true),
			WithNoSandbox(true),
			WithTimezone("Europe/Berlin"),
			WithLocale("en-US"),
			WithNavigateSettle(settle),
		)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	base := os.Getenv("KITE_OBSTACLE_BASE_URL")
	if base == "" {
		base = newObstacleServer(t)
	}
	wait := time.Duration(m.WaitSecs) * time.Second
	if wait <= 0 {
		wait = 3 * time.Second
	}

	report := obstacleReport{Engine: "kite", NavigateSettle: settle, Runs: runs, Warmup: warmup, Stages: len(m.Stages)}
	for _, st := range m.Stages {
		for i := 0; i < warmup; i++ {
			_, _, _ = runObstacleStageOnce(ctx, p, base, st, wait)
		}
		times := make([]float64, 0, runs)
		var lastPass bool
		var lastDetail string
		for i := 0; i < runs; i++ {
			pass, detail, ms := runObstacleStageOnce(ctx, p, base, st, wait)
			times = append(times, ms)
			lastPass = pass
			lastDetail = detail
		}
		res := obstacleStageResult{
			Name:     st.Name,
			Category: st.Category,
			Type:     st.Type,
			Pass:     lastPass,
			MinMs:    round1(minFloat(times)),
			MedianMs: round1(medianFloat(times)),
			Detail:   lastDetail,
		}
		report.Results = append(report.Results, res)
		if lastPass {
			report.Passed++
		}
		status := "PASS"
		if !lastPass {
			status = "FAIL"
		}
		t.Logf("%-24s %-10s %-4s min=%8.1fms med=%8.1fms  %s", st.Name, st.Category, status, res.MinMs, res.MedianMs, res.Detail)
		if !lastPass && (strict || st.Type != "dump") {
			t.Errorf("stage %s failed: %s", st.Name, lastDetail)
		}
	}
	t.Logf("summary: %d/%d stages passed; runs=%d warmup=%d", report.Passed, report.Stages, runs, warmup)
	if path := os.Getenv("KITE_OBSTACLE_JSON"); path != "" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}
