// kz is a small, dependency-free, Helix-inspired selection-first editor with
// built-in LSP support.
package main

import (
	"flag"
	"fmt"
	"os"

	"kakuzo/internal/config"
	"kakuzo/internal/editor"
	"kakuzo/internal/term"
)

const version = "0.1.0"

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	var printDefaults bool
	flag.BoolVar(&printDefaults, "config-defaults", false, "print a config.toml filled with built-in defaults and exit")
	flag.BoolVar(&printDefaults, "print-config", false, "alias for -config-defaults")
	noLSP := flag.Bool("no-lsp", false, "disable built-in LSP client")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: kz [options] [file]\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "Selection-first editor inspired by Kakoune and Helix.\n\nOptions:\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("kz", version)
		return
	}
	if printDefaults {
		fmt.Print(config.DefaultTOML())
		return
	}
	if *noLSP {
		_ = os.Setenv("KZ_NO_LSP", "1")
	}
	path := ""
	if flag.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "kz: too many arguments (usage: kz [options] [file])")
		os.Exit(2)
	}
	if flag.NArg() == 1 {
		path = flag.Arg(0)
	}

	ed, err := editor.New(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "kz:", err)
		os.Exit(1)
	}
	t, err := term.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "kz: cannot open terminal:", err)
		os.Exit(1)
	}
	defer func() {
		_ = t.Close()
	}()
	if err := ed.Run(t); err != nil {
		fmt.Fprintln(os.Stderr, "kz:", err)
		os.Exit(1)
	}
}
