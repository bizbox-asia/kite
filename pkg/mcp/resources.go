package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func (s *Server) listResources() []map[string]any {
	out := []map[string]any{
		{
			"uri":         "kite://page/current/snapshot",
			"name":        "Current Page Snapshot",
			"description": "Live accessibility snapshot of the active page",
			"mimeType":    "text/plain",
		},
		{
			"uri":         "kite://page/current/read",
			"name":        "Current Page Markdown",
			"description": "Live markdown content of the active page",
			"mimeType":    "text/markdown",
		},
	}
	rootDir, err := s.pathPolicy().rootDir()
	if err != nil || rootDir == "" {
		return out
	}
	_ = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if len(out) >= 100 {
			return filepath.SkipAll
		}
		rel, rErr := filepath.Rel(rootDir, path)
		if rErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		mt := mime.TypeByExtension(filepath.Ext(rel))
		if mt == "" {
			mt = "application/octet-stream"
		}
		out = append(out, map[string]any{
			"uri":      "kite://artifacts/" + rel,
			"name":     rel,
			"mimeType": mt,
		})
		return nil
	})
	return out
}

func (s *Server) listResourceTemplates() []map[string]any {
	return []map[string]any{
		{
			"uriTemplate": "kite://artifacts/{path}",
			"name":        "Kite Output Artifact",
			"description": "Read a saved file inside --output-dir",
		},
	}
}

func (s *Server) readResource(ctx context.Context, params json.RawMessage) (map[string]any, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.URI == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "resources/read requires uri"}
	}
	switch p.URI {
	case "kite://page/current/snapshot":
		pg, err := s.currentPage(ctx)
		if err != nil {
			return nil, &rpcError{Code: codeInternalError, Message: err.Error()}
		}
		snap, err := pg.Snapshot(ctx, kite.SnapshotOptions{IncludeSensitiveValues: s.opts.IncludeSecrets})
		if err != nil {
			return nil, &rpcError{Code: codeInternalError, Message: err.Error()}
		}
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": "text/plain",
				"text":     snap.String(),
			}},
		}, nil
	case "kite://page/current/read":
		pg, err := s.currentPage(ctx)
		if err != nil {
			return nil, &rpcError{Code: codeInternalError, Message: err.Error()}
		}
		md, err := pg.Read(ctx, kite.ReadOptions{})
		if err != nil {
			return nil, &rpcError{Code: codeInternalError, Message: err.Error()}
		}
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": "text/markdown",
				"text":     md,
			}},
		}, nil
	}
	const prefix = "kite://artifacts/"
	if !strings.HasPrefix(p.URI, prefix) {
		return nil, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("unknown resource uri %q", p.URI)}
	}
	rel := strings.TrimPrefix(p.URI, prefix)
	data, ok := s.getCachedArtifact(rel)
	if !ok {
		var err error
		data, _, err = s.pathPolicy().ReadFile(rel)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, &rpcError{Code: codeInvalidParams, Message: err.Error()}
			}
			return nil, &rpcError{Code: codeInvalidParams, Message: err.Error()}
		}
	}
	ext := strings.ToLower(filepath.Ext(rel))
	mt := mime.TypeByExtension(ext)
	switch ext {
	case ".md", ".txt", ".json", ".har", ".html", ".csv", ".jsonl", ".log":
		if mt == "" {
			mt = "text/plain"
		}
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": mt,
				"text":     string(data),
			}},
		}, nil
	default:
		if mt == "" {
			mt = "application/octet-stream"
		}
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": mt,
				"blob":     base64.StdEncoding.EncodeToString(data),
			}},
		}, nil
	}
}
