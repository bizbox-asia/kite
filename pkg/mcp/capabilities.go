package mcp

import (
	"encoding/json"
	"strings"
	"time"
)

const capabilitiesContractVersion = 1

type capabilitiesToolsets struct {
	Active string   `json:"active"`
	Tools  []string `json:"tools"`
}

type capabilitiesFlags struct {
	Headless        bool   `json:"headless"`
	AllowPrivateNet bool   `json:"allow_private_net"`
	MaxSessions     int    `json:"max_sessions"`
	CallTimeout     string `json:"call_timeout"`
	Toolset         string `json:"toolset"`
	AttachMode      bool   `json:"attach_mode"`
	Downloads       bool   `json:"downloads"`
	IncludeSecrets  bool   `json:"include_secrets"`
}

type capabilitiesLimits struct {
	MaxPages     int `json:"max_pages"`
	MaxSteps     int `json:"max_steps"`
	MaxBodyBytes int `json:"max_body_bytes"`
	MaxCalls     int `json:"max_calls,omitempty"`
	MaxBytesOut  int `json:"max_bytes_out,omitempty"`
	MaxWallMs    int `json:"max_wall_ms,omitempty"`
}

type capabilitiesPolicy struct {
	Active bool `json:"active"`
}

type capabilitiesPaths struct {
	OutputDir   string   `json:"output_dir"`
	ProfileRoot string   `json:"profile_root"`
	UploadRoots []string `json:"upload_roots,omitempty"`
	AuditLog    string   `json:"audit_log,omitempty"`
}

type capabilities struct {
	Version         string               `json:"version"`
	Toolsets        capabilitiesToolsets `json:"toolsets"`
	Flags           capabilitiesFlags    `json:"flags"`
	Limits          capabilitiesLimits   `json:"limits"`
	Policy          capabilitiesPolicy   `json:"policy"`
	Paths           capabilitiesPaths    `json:"paths"`
	ContractVersion int                  `json:"contract_version"`
}

func normalizedToolset(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "full"
	}
	return v
}

func normalizedMaxSessions(v int) int {
	if v <= 0 {
		return 8
	}
	if v > 32 {
		return 32
	}
	return v
}

func formatCallTimeout(v time.Duration) string {
	switch {
	case v < 0:
		return "disabled"
	case v == 0:
		return "30s"
	default:
		return v.String()
	}
}

func (s *Server) capabilities() capabilities {
	tools := make([]string, 0, len(s.tools))
	for _, t := range s.tools {
		tools = append(tools, t.Name)
	}
	paths := capabilitiesPaths{AuditLog: s.opts.AuditLog}
	if root, err := s.pathPolicy().rootDir(); err == nil {
		paths.OutputDir = root
	}
	if root, err := s.profilePathPolicy().rootDir(); err == nil {
		paths.ProfileRoot = root
	}
	if roots := s.effectiveUploadRoots(); len(roots) > 0 && (len(s.opts.UploadRoots) > 0 || s.policyActive()) {
		paths.UploadRoots = append([]string(nil), roots...)
	}
	version := s.opts.ServerVersion
	if version == "" {
		version = "0.0.0"
	}
	return capabilities{
		Version: version,
		Toolsets: capabilitiesToolsets{
			Active: normalizedToolset(s.opts.Toolset),
			Tools:  tools,
		},
		Flags: capabilitiesFlags{
			Headless:        s.opts.Headless,
			AllowPrivateNet: s.effectiveAllowPrivateNet(),
			MaxSessions:     s.effectiveMaxSessions(),
			CallTimeout:     formatCallTimeout(s.opts.CallTimeout),
			Toolset:         normalizedToolset(s.opts.Toolset),
			AttachMode:      s.opts.CDPEndpoint != "",
			Downloads:       s.opts.DownloadDir != "",
			IncludeSecrets:  s.includeSecrets(),
		},
		Limits: capabilitiesLimits{
			MaxPages:     s.effectiveMaxPages(),
			MaxSteps:     25,
			MaxBodyBytes: s.effectiveMaxBodyBytes(),
			MaxCalls:     s.effectiveMaxCalls(),
			MaxBytesOut:  s.effectiveMaxBytesOut(),
			MaxWallMs:    s.effectiveMaxWallMs(),
		},
		Policy:          capabilitiesPolicy{Active: s.policyActive()},
		Paths:           paths,
		ContractVersion: capabilitiesContractVersion,
	}
}

func (s *Server) capabilitiesJSON() string {
	b, err := json.Marshal(s.capabilities())
	if err != nil {
		return "{}"
	}
	return string(b)
}

func (s *Server) capabilitiesResult() ToolResult {
	cap := s.capabilities()
	res := jsonText(cap)
	res.StructuredContent = cap
	return res
}
