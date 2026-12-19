package main

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/alexrios/vego"
)

// version is injected at build time via -ldflags "-X main.version=...".
// When empty, it falls back to vego.Version.
var version = ""

const usageText = `Usage:
  vego render <spec.vl.json|-> -o <out.svg|out.png|-> [flags]
  vego <spec.vl.json|-> -o <out.svg|out.png|-> [flags]
  vego version
  vego help [command]

Render Vega-Lite v5 specifications offline to SVG and/or PNG in pure Go
(zero Chrome, zero Node.js, zero network access).

Commands:
  render     Render a Vega-Lite v5 spec to SVG and/or PNG
  version    Print the vego version
  help       Show help for vego or a specific command

Run "vego render --help" or "vego help render" for render flags and examples.
`

func resolvedVersion() string {
	if v := strings.TrimSpace(version); v != "" {
		return v
	}
	return vego.Version
}

func main() {
	// Ignore SIGPIPE so writing to a closed stdout pipe returns EPIPE
	// instead of terminating with a signal; EPIPE exits 0 quietly.
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "vego: a command or spec file is required")
		_, _ = io.WriteString(stderr, usageText)
		return 2
	}

	switch args[0] {
	case "-h", "--help":
		_, _ = io.WriteString(stdout, usageText)
		return 0
	case "help":
		if len(args) == 1 {
			_, _ = io.WriteString(stdout, usageText)
			return 0
		}
		if len(args) > 2 {
			_, _ = fmt.Fprintln(stderr, "vego: usage: vego help [command]")
			return 2
		}
		switch args[1] {
		case "render":
			_, _ = io.WriteString(stdout, renderUsageText)
			return 0
		case "version", "help":
			_, _ = io.WriteString(stdout, usageText)
			return 0
		default:
			_, _ = fmt.Fprintf(stderr, "vego: unknown command %q\n", args[1])
			_, _ = io.WriteString(stderr, usageText)
			return 2
		}
	case "version", "--version", "-v":
		if len(args) > 1 {
			_, _ = fmt.Fprintln(stderr, "vego: version takes no arguments")
			return 2
		}
		_, _ = fmt.Fprintf(stdout, "vego %s\n", resolvedVersion())
		return 0
	case "render":
		return runRender(args[1:], stdin, stdout, stderr)
	default:
		return runRender(args, stdin, stdout, stderr)
	}
}
