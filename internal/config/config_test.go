package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestParseTOML(t *testing.T) {
	src := `# kz config
tab_size = 2 # inline comment
no_lsp = true

[servers]
".zz" = ["python3", "fake_lsp.py"]
".go" = [
  "gopls",
  "-remote=auto",
]

[keys.insert]
"jk" = "normal"
"<c-s>" = 'save'

[keys."*"]
"<c-q>" = "quit!"
`
	doc, err := parseTOML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if doc["tab_size"] != 2 || doc["no_lsp"] != true {
		t.Fatalf("scalars = %v, %v", doc["tab_size"], doc["no_lsp"])
	}
	servers := doc["servers"].(map[string]any)
	if got := servers[".zz"]; !reflect.DeepEqual(got, []any{"python3", "fake_lsp.py"}) {
		t.Fatalf("servers[.zz] = %#v", got)
	}
	if got := servers[".go"]; !reflect.DeepEqual(got, []any{"gopls", "-remote=auto"}) {
		t.Fatalf("servers[.go] = %#v", got)
	}
	keys := doc["keys"].(map[string]any)
	insert := keys["insert"].(map[string]any)
	if insert["jk"] != "normal" || insert["<c-s>"] != "save" {
		t.Fatalf("insert keys = %#v", insert)
	}
	all := keys["*"].(map[string]any)
	if all["<c-q>"] != "quit!" {
		t.Fatalf("global keys = %#v", all)
	}
}

func TestParseTOMLAltEsc(t *testing.T) {
	doc, err := parseTOML([]byte("alt_esc = true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if doc["alt_esc"] != true {
		t.Fatalf("alt_esc = %#v", doc["alt_esc"])
	}
	var cfg Config
	applyTOML(&cfg, doc)
	if !cfg.AltEsc {
		t.Fatal("applyTOML did not set AltEsc")
	}
}

func TestParseTOMLHighlight(t *testing.T) {
	doc, err := parseTOML([]byte("highlight = false\n"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	applyTOML(&cfg, doc)
	if cfg.Highlight {
		t.Fatal("applyTOML did not disable highlighting")
	}
}

func TestParseTOMLRelativeLines(t *testing.T) {
	doc, err := parseTOML([]byte("relative_lines = true\n"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	applyTOML(&cfg, doc)
	if !cfg.RelativeLines {
		t.Fatal("applyTOML did not enable relative line numbers")
	}
	if Default().RelativeLines {
		t.Fatal("relative line numbers should be off by default")
	}
}

func TestParseTOMLStringEscapes(t *testing.T) {
	doc, err := parseTOML([]byte("a = \"line\\n\\\"q\\\"\\u2603\"\nb = 'raw\\n'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if doc["a"] != "line\n\"q\"\u2603" || doc["b"] != `raw\n` {
		t.Fatalf("strings = %#v", doc)
	}
}

func TestDefaultTOMLMatchesDefaults(t *testing.T) {
	src := DefaultTOML()
	for _, want := range []string{
		"tab_size = " + strconv.Itoa(defaultTabSize),
		"no_lsp = false", "alt_esc = false", "highlight = true",
		"relative_lines = false", "[whitespace]",
		"tab = \"\"", "space = \"\"", "eol = \"\"", "trailing = false",
		"[servers]", "[keys.normal]", "[keys.insert]",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated config missing %q:\n%s", want, src)
		}
	}
	doc, err := parseTOML([]byte(src))
	if err != nil {
		t.Fatalf("generated config is not valid TOML: %v\n%s", err, src)
	}
	cfg := Default()
	applyTOML(&cfg, doc)
	if !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("generated config changes defaults: got %#v, want %#v", cfg, Default())
	}
}

func TestParseTOMLWhitespace(t *testing.T) {
	src := `[whitespace]
tab = "→"
space = "·"
eol = "↵"
trailing = true
`
	doc, err := parseTOML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	applyTOML(&cfg, doc)
	want := WhitespaceConfig{Tab: "→", Space: "·", EOL: "↵", Trailing: true}
	if cfg.Whitespace != want {
		t.Fatalf("whitespace = %#v, want %#v", cfg.Whitespace, want)
	}
}

func TestLoadWithoutFilesUsesDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if got := Load(); !reflect.DeepEqual(got, Default()) {
		t.Fatalf("Load() = %#v, want %#v", got, Default())
	}
}

func TestLoadMergesJSONAndTOML(t *testing.T) {
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, "kz")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(`{"tab_size":8,"no_lsp":true,"servers":{".go":["gopls"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("tab_size = 2\n\n[keys.insert]\n\"jk\" = \"normal\"\n\n[servers]\n\".zz\" = [\"zls\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Load()
	if cfg.TabSize != 2 || !cfg.NoLSP {
		t.Fatalf("cfg = %+v", cfg)
	}
	if cfg.AltEsc {
		t.Fatalf("alt_esc should default false: %+v", cfg)
	}
	if got := cfg.CommandForExt(".zz"); !reflect.DeepEqual(got, []string{"zls"}) {
		t.Fatalf(".zz = %v", got)
	}
	if got := cfg.CommandForExt(".go"); !reflect.DeepEqual(got, []string{"gopls"}) {
		t.Fatalf(".go = %v", got)
	}
	if cfg.Keys["insert"]["jk"] != "normal" {
		t.Fatalf("keys = %#v", cfg.Keys)
	}
}
