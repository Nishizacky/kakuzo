// Package config loads the optional kz configuration (TOML, with JSON
// fallback) using only the standard library.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Config is the ~/.config/kz/config.toml (or config.json) schema.
type Config struct {
	// Servers maps a file extension (e.g. ".go") to a language server command.
	Servers map[string][]string `json:"servers"`
	// NoLSP disables the built-in LSP client.
	NoLSP bool `json:"no_lsp"`
	// TabSize sets the number of spaces used by formatting requests.
	TabSize int `json:"tab_size"`
	// AltEsc makes ESC followed by a printable rune decode as Alt+rune
	// (opt-in, for terminals that send Option/Alt this way). Default false
	// keeps ESC then rune, so fast Esc+key sequences are never swallowed.
	AltEsc bool `json:"alt_esc"`
	// Keys maps a mode ("normal", "insert", "command", "search", "help", or
	// "*" for all modes) to key-sequence -> action-name bindings.
	Keys map[string]map[string]string `json:"keys"`
}

// Load reads config.json if present, then config.toml (TOML wins on conflict).
// Missing or malformed config returns an empty/default Config rather than
// failing startup.
func Load() Config {
	var cfg Config
	if data, err := os.ReadFile(Path()); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	if data, err := os.ReadFile(TOMLPath()); err == nil {
		if doc, err := parseTOML(data); err == nil {
			applyTOML(&cfg, doc)
		}
	}
	if cfg.TabSize <= 0 {
		cfg.TabSize = 4
	}
	return cfg
}

// Path returns the legacy JSON config file path.
func Path() string { return configFile("config.json") }

// TOMLPath returns the TOML config file path.
func TOMLPath() string { return configFile("config.toml") }

func configFile(name string) string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "kz", name)
}

// CommandForExt returns a configured server command for ext, if any.
func (c Config) CommandForExt(ext string) []string {
	ext = strings.ToLower(ext)
	if cmd, ok := c.Servers[ext]; ok && len(cmd) > 0 {
		return cmd
	}
	return nil
}

func applyTOML(cfg *Config, doc map[string]any) {
	if v, ok := doc["tab_size"].(int); ok {
		cfg.TabSize = v
	}
	if v, ok := doc["no_lsp"].(bool); ok {
		cfg.NoLSP = v
	}
	if v, ok := doc["alt_esc"].(bool); ok {
		cfg.AltEsc = v
	}
	if servers, ok := doc["servers"].(map[string]any); ok {
		if cfg.Servers == nil {
			cfg.Servers = map[string][]string{}
		}
		for ext, raw := range servers {
			if cmd := stringSlice(raw); len(cmd) > 0 {
				cfg.Servers[strings.ToLower(ext)] = cmd
			}
		}
	}
	if keys, ok := doc["keys"].(map[string]any); ok {
		if cfg.Keys == nil {
			cfg.Keys = map[string]map[string]string{}
		}
		for mode, raw := range keys {
			table, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			mode = strings.ToLower(mode)
			if cfg.Keys[mode] == nil {
				cfg.Keys[mode] = map[string]string{}
			}
			for seq, action := range table {
				if a, ok := action.(string); ok {
					cfg.Keys[mode][seq] = a
				}
			}
		}
	}
}

func stringSlice(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
