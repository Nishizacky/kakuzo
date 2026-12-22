package lsp

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ServerConfig is a language server executable and its arguments.
type ServerConfig struct {
	Command    []string
	LanguageID string
}

// ServerForPath returns a built-in server command for path when installed.
func ServerForPath(path string) (ServerConfig, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		return ServerConfig{[]string{"gopls"}, "go"}, true
	case ".rs":
		return ServerConfig{[]string{"rust-analyzer"}, "rust"}, true
	case ".py":
		return ServerConfig{[]string{"pyright-langserver", "--stdio"}, "python"}, true
	case ".ts", ".tsx":
		return ServerConfig{[]string{"typescript-language-server", "--stdio"}, "typescript"}, true
	case ".js", ".jsx", ".mjs":
		return ServerConfig{[]string{"typescript-language-server", "--stdio"}, "javascript"}, true
	case ".c", ".h":
		return ServerConfig{[]string{"clangd"}, "c"}, true
	case ".cpp", ".cc", ".cxx", ".hpp", ".hh":
		return ServerConfig{[]string{"clangd"}, "cpp"}, true
	case ".lua":
		return ServerConfig{[]string{"lua-language-server"}, "lua"}, true
	case ".sh":
		return ServerConfig{[]string{"bash-language-server", "start"}, "shellscript"}, true
	case ".json":
		return ServerConfig{[]string{"vscode-json-languageserver", "--stdio"}, "json"}, true
	}
	return ServerConfig{}, false
}

// Available reports whether the server's executable is on PATH.
func (s ServerConfig) Available() bool {
	if len(s.Command) == 0 {
		return false
	}
	_, err := exec.LookPath(s.Command[0])
	return err == nil
}

// URIFromPath converts a filesystem path to a file:// URI.
func URIFromPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	return u.String()
}

// PathFromURI converts a file:// URI back to a filesystem path.
func PathFromURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return uri
	}
	return filepath.FromSlash(u.Path)
}

// RootURI returns the file:// URI of the working directory.
func RootURI() string {
	wd, err := os.Getwd()
	if err != nil {
		return URIFromPath(".")
	}
	return URIFromPath(wd)
}
