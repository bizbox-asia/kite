package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func screenshotImageSize(data []byte) (int, int) {
	// Fast path for PNG without fully decoding pixels.
	if len(data) >= 24 && string(data[1:4]) == "PNG" {
		return int(binary.BigEndian.Uint32(data[16:20])), int(binary.BigEndian.Uint32(data[20:24]))
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		return cfg.Width, cfg.Height
	}
	return 0, 0
}

const maxInlineScreenshotBytes = 2 * 1024 * 1024

// deliverScreenshot builds the screenshot tool result: inline image + text
// when within maxInlineScreenshotBytes, otherwise a notice explaining why the
// image was omitted.
func deliverScreenshot(path string, data []byte, format string) ToolResult {
	if len(data) <= maxInlineScreenshotBytes {
		return ToolResult{
			Content: []Content{
				{Type: "text", Text: "Saved to " + path},
				{Type: "image", Data: base64.StdEncoding.EncodeToString(data), MimeType: "image/" + format},
			},
		}
	}
	return toolText(fmt.Sprintf("Saved to %s (inline image omitted: %d bytes > %d limit; read from file or use format=jpeg/webp)", path, len(data), maxInlineScreenshotBytes))
}

// callExtraMedia handles screenshot, PDF, trace, screencast, heap snapshot and
// Lighthouse tools.
func (s *Server) callExtraMedia(ctx context.Context, name string, args map[string]any) (ToolResult, bool, *rpcError) {
	switch name {
	case "screenshot":
		name, _ := args["name"].(string)
		if strings.TrimSpace(name) == "" {
			name = fmt.Sprintf("screenshot-%d", time.Now().UnixNano())
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		fullPage, _ := args["full_page"].(bool)
		ref, _ := args["ref"].(string)
		selector, _ := args["selector"].(string)
		format, _ := args["format"].(string)
		if format == "" {
			if saveTo, _ := args["save_to"].(string); saveTo != "" {
				switch strings.ToLower(filepath.Ext(saveTo)) {
				case ".jpg", ".jpeg":
					format = "jpeg"
				case ".webp":
					format = "webp"
				}
			}
		}
		if format == "" {
			format = "png"
		}
		quality := 0
		if q, ok := numberArg(args, "quality"); ok {
			quality = int(q)
		}
		data, err := p.CaptureScreenshot(ctx, kite.ScreenshotOptions{FullPage: fullPage, Ref: ref, Selector: selector, Format: format, Quality: quality})
		if err != nil {
			return toolError(err), true, nil
		}
		rel := "screenshots/" + filepath.Base(name) + "." + format
		if saveTo, _ := args["save_to"].(string); strings.TrimSpace(saveTo) != "" {
			rel = saveTo
		}
		path, err := s.pathPolicy().WriteFile(rel, data)
		if err != nil {
			return toolError(err), true, nil
		}
		var res ToolResult
		if inline, _ := args["inline"].(bool); inline {
			res = deliverScreenshot(path, data, format)
		} else {
			res = toolText("Saved to " + path)
		}
		w, h := screenshotImageSize(data)
		sc := map[string]any{
			"ok":        true,
			"data":      "",
			"saved_to":  path,
			"bytes":     len(data),
			"format":    format,
			"mime_type": "image/" + format,
		}
		if w > 0 && h > 0 {
			sc["width"] = w
			sc["height"] = h
		}
		res.StructuredContent = sc
		return res, true, nil

	case "pdf":
		dir, _ := args["file_path"].(string)
		if dir == "" {
			dir = "pdfs"
		}
		var name string
		if raw, ok := args["file_name"]; ok && raw != nil {
			str, isString := raw.(string)
			if !isString {
				return toolError(errors.New("file_name must be a string")), true, nil
			}
			var err error
			name, err = validatePDFFileName(str)
			if err != nil {
				return toolError(err), true, nil
			}
		} else {
			name = fmt.Sprintf("page-%d.pdf", time.Now().UnixNano())
		}
		rel := strings.ReplaceAll(dir, "\\", "/") + "/" + name
		policy := s.pathPolicy()
		if _, err := policy.OutputPath(rel); err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		data, err := p.PDF(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		path, err := policy.WriteFile(rel, data)
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText("Saved to " + path), true, nil

	case "trace_start":
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var categories []string
		if raw, ok := args["categories"]; ok && raw != nil {
			categories, err = decodeArg[[]string](args, "categories")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		if err := b.StartTrace(ctx, categories...); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Trace started"), true, nil

	case "trace_stop":
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		trace, err := b.StopTrace(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		pathArg, _ := args["path"].(string)
		if pathArg == "" {
			pathArg = fmt.Sprintf("traces/trace-%d.json", time.Now().UnixNano())
		}
		path, err := s.pathPolicy().WriteFile(pathArg, trace)
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Saved trace (%d bytes) to %s", len(trace), path)), true, nil

	case "trace_analyze":
		path, err := argString(args, "path")
		if err != nil {
			return toolError(err), true, nil
		}
		data, _, err := s.pathPolicy().ReadFile(path)
		if err != nil {
			return toolError(err), true, nil
		}
		insight, err := kite.AnalyzeTrace(data)
		if err != nil {
			return toolError(err), true, nil
		}
		ib, mErr := json.Marshal(insight)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("traces/trace-%d.json", time.Now().UnixNano()), string(ib)), true, nil

	case "trace_export":
		path, err := argString(args, "path")
		if err != nil {
			return toolError(err), true, nil
		}
		data, _, err := s.pathPolicy().ReadFile(path)
		if err != nil {
			return toolError(err), true, nil
		}
		meta := kite.TraceMeta{}
		meta.URL, _ = args["url"].(string)
		meta.Title, _ = args["title"].(string)
		meta.Note, _ = args["note"].(string)
		pkg, err := kite.PackageTrace(data, meta)
		if err != nil {
			return toolError(err), true, nil
		}
		out, _ := args["out"].(string)
		if out == "" {
			out = "traces/" + filepath.Base(path) + ".exported.json"
		}
		written, err := s.pathPolicy().WriteFile(out, pkg)
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Exported trace (%d bytes) to %s", len(pkg), written)), true, nil

	case "screencast_start":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var opts kite.ScreencastOptions
		opts.Format, _ = args["format"].(string)
		if q, ok := numberArg(args, "quality"); ok {
			opts.Quality = int(q)
		}
		if w, ok := numberArg(args, "max_width"); ok {
			opts.MaxWidth = int(w)
		}
		if hgt, ok := numberArg(args, "max_height"); ok {
			opts.MaxHeight = int(hgt)
		}
		if n, ok := numberArg(args, "every_nth_frame"); ok {
			opts.EveryNthFrame = int(n)
		}
		if err := p.StartScreencast(ctx, opts); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Screencast started"), true, nil

	case "screencast_stop":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		dirArg, _ := args["dir"].(string)
		if dirArg == "" {
			dirArg = "screencast"
		}
		dir, err := s.pathPolicy().EnsureDir(dirArg)
		if err != nil {
			return toolError(err), true, nil
		}
		paths, err := p.StopScreencast(ctx, dir)
		if err != nil {
			return toolError(err), true, nil
		}
		msg := fmt.Sprintf("Saved %d frames to %s", len(paths), dir)
		if wantVideo, _ := args["video"].(bool); wantVideo {
			fps := 10
			if f, ok := numberArg(args, "fps"); ok && f > 0 {
				fps = int(f)
			}
			out := filepath.Join(dir, "video.mp4")
			if err := kite.FramesToMP4(ctx, paths, out, fps); err != nil {
				return toolError(err), true, nil
			}
			msg += "; video " + out
		}
		return toolText(msg), true, nil

	case "heap_snapshot":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		data, err := p.HeapSnapshot(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		pathArg, _ := args["path"].(string)
		if pathArg == "" {
			pathArg = fmt.Sprintf("heap/heap-%d.json", time.Now().UnixNano())
		}
		path, err := s.pathPolicy().WriteFile(pathArg, data)
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Saved heap snapshot (%d bytes) to %s", len(data), path)), true, nil

	case "export_har":
		allTabs, _ := args["all_tabs"].(bool)
		harOpt := kite.HAROptions{IncludeSecrets: s.includeSecrets()}
		var (
			data []byte
			err  error
		)
		if allTabs {
			b, bErr := s.ensureBrowser(ctx)
			if bErr != nil {
				return toolError(bErr), true, nil
			}
			data, err = b.ExportHAR(harOpt)
		} else {
			p, pErr := s.currentPage(ctx)
			if pErr != nil {
				return toolError(pErr), true, nil
			}
			data, err = p.ExportHAR(harOpt)
		}
		if err != nil {
			return toolError(err), true, nil
		}
		pathArg, _ := args["path"].(string)
		if pathArg == "" {
			pathArg = fmt.Sprintf("har/trace-%d.har", time.Now().UnixNano())
		}
		path, err := s.pathPolicy().WriteFile(pathArg, data)
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Saved HAR (%d bytes) to %s", len(data), path)), true, nil

	case "performance_metrics":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		metrics, err := p.PerformanceMetrics(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		mb, mErr := json.Marshal(metrics)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("perf/metrics-%d.json", time.Now().UnixNano()), string(mb)), true, nil

	case "downloads":
		action, err := argString(args, "action")
		if err != nil {
			return toolError(err), true, nil
		}
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		switch action {
		case "enable":
			dirArg, _ := args["dir"].(string)
			if dirArg == "" {
				dirArg = "downloads"
			}
			dir, err := s.pathPolicy().EnsureDir(dirArg)
			if err != nil {
				return toolError(err), true, nil
			}
			if err := b.SetDownloadDir(ctx, dir); err != nil {
				return toolError(err), true, nil
			}
			return toolText("Downloads enabled in " + dir), true, nil
		case "list":
			list := b.Downloads()
			if !s.includeSecrets() {
				for i := range list {
					list[i].URL = kite.RedactSecrets(list[i].URL)
				}
			}
			lb, mErr := json.Marshal(list)
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			return s.deliverTextOutput(args, fmt.Sprintf("downloads/downloads-%d.json", time.Now().UnixNano()), string(lb)), true, nil
		case "wait":
			timeout := 30 * time.Second
			if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
				timeout = time.Duration(ms) * time.Millisecond
			}
			var afterSeq []int64
			if seq, ok := numberArg(args, "after_seq"); ok {
				afterSeq = append(afterSeq, int64(seq))
			}
			d, err := b.WaitDownload(ctx, timeout, afterSeq...)
			if err != nil {
				return toolError(err), true, nil
			}
			if !s.includeSecrets() {
				d.URL = kite.RedactSecrets(d.URL)
			}
			return jsonText(d), true, nil
		case "get":
			guid, err := argString(args, "guid")
			if err != nil {
				return toolError(err), true, nil
			}
			d, ok := b.DownloadByGUID(guid)
			if !ok {
				return toolError(fmt.Errorf("download %q not found", guid)), true, nil
			}
			if !s.includeSecrets() {
				d.URL = kite.RedactSecrets(d.URL)
			}
			return jsonText(d), true, nil
		default:
			return toolError(fmt.Errorf("unknown downloads action %q", action)), true, nil
		}

	case "lighthouse_audit":
		url, _ := args["url"].(string)
		if url == "" {
			p, err := s.currentPage(ctx)
			if err != nil {
				return toolError(err), true, nil
			}
			v, err := p.Eval(ctx, "location.href")
			if err != nil {
				return toolError(err), true, nil
			}
			url = v.String()
		}
		if err := kite.ValidateLighthouseURL(url); err != nil {
			return toolError(err), true, nil
		}
		if err := s.validateURLPolicy(url); err != nil {
			return toolError(err), true, nil
		}
		if err := validateNavigationRedirectsWithCheck(ctx, url, s.effectiveAllowPrivateNet(), s.checkHostPolicy); err != nil {
			return toolError(err), true, nil
		}
		var opts kite.LighthouseOptions
		if raw, ok := args["categories"]; ok && raw != nil {
			var err error
			opts.Categories, err = decodeArg[[]string](args, "categories")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		if err := kite.ValidateLighthouseCategories(opts.Categories); err != nil {
			return toolError(err), true, nil
		}
		pathArg, _ := args["path"].(string)
		if pathArg == "" {
			pathArg = fmt.Sprintf("lighthouse/lh-%d.json", time.Now().UnixNano())
		}
		policy := s.pathPolicy()
		tmpDir, err := os.MkdirTemp("", "kite-lh-*")
		if err != nil {
			return toolError(err), true, nil
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()
		tmpOut := filepath.Join(tmpDir, "report.json")
		report, err := kite.LighthouseAudit(ctx, url, tmpOut, opts)
		if err != nil {
			return toolError(err), true, nil
		}
		savedPath, err := policy.WriteFile(pathArg, report)
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Saved Lighthouse report (%d bytes) to %s", len(report), savedPath)), true, nil

	}
	return ToolResult{}, false, nil
}
