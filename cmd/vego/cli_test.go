package main

import (
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexrios/vego"
)

const sampleBarSpec = `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": "Monthly Active Users",
  "data": {
    "values": [
      {"month": "2026-03-01", "mau": 10000},
      {"month": "2026-05-01", "mau": 10735},
      {"month": "2026-08-01", "mau": 11300}
    ],
    "format": {"parse": {"month": "date:'%Y-%m-%d'"}}
  },
  "mark": "bar",
  "encoding": {
    "x": {
      "field": "month",
      "type": "ordinal",
      "timeUnit": "yearmonth",
      "axis": {"title": null, "format": "%b/%y"}
    },
    "y": {
      "field": "mau",
      "type": "quantitative",
      "axis": {"title": "Active users", "format": ",.0f"}
    }
  }
}`

func writeTestFile(t *testing.T, dir, rel, content string) string {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", full, err)
	}
	return full
}

func TestHelpAndUsage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "no args exits 2",
			args:       nil,
			wantCode:   2,
			wantStderr: "a command or spec file is required",
		},
		{
			name:       "dash h",
			args:       []string{"-h"},
			wantCode:   0,
			wantStdout: "Usage:",
		},
		{
			name:       "double dash help",
			args:       []string{"--help"},
			wantCode:   0,
			wantStdout: "vego render",
		},
		{
			name:       "help command",
			args:       []string{"help"},
			wantCode:   0,
			wantStdout: "Commands:",
		},
		{
			name:       "help render",
			args:       []string{"help", "render"},
			wantCode:   0,
			wantStdout: "--max-pixels",
		},
		{
			name:       "render --help",
			args:       []string{"render", "--help"},
			wantCode:   0,
			wantStdout: "--timeout",
		},
		{
			name:       "help version",
			args:       []string{"help", "version"},
			wantCode:   0,
			wantStdout: "Usage:",
		},
		{
			name:       "help unknown command",
			args:       []string{"help", "nonexistent"},
			wantCode:   2,
			wantStderr: `unknown command "nonexistent"`,
		},
		{
			name:       "help too many args",
			args:       []string{"help", "render", "extra"},
			wantCode:   2,
			wantStderr: "usage: vego help [command]",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d (stdout=%q stderr=%q)", code, tc.wantCode, stdout.String(), stderr.String())
			}
			if tc.wantStdout != "" && !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Errorf("stdout %q missing %q", stdout.String(), tc.wantStdout)
			}
			if tc.wantStderr != "" && !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Errorf("stderr %q missing %q", stderr.String(), tc.wantStderr)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()

	want := "vego " + vego.Version + "\n"
	for _, flag := range []string{"version", "--version", "-v"} {
		t.Run(flag, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run([]string{flag}, strings.NewReader(""), &stdout, &stderr)
			if code != 0 {
				t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
			}
			if stdout.String() != want {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
		})
	}

	t.Run("version rejects extra args", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		code := run([]string{"version", "extra"}, strings.NewReader(""), &stdout, &stderr)
		if code != 2 {
			t.Fatalf("exit code = %d, want 2", code)
		}
		if !strings.Contains(stderr.String(), "version takes no arguments") {
			t.Errorf("unexpected stderr: %q", stderr.String())
		}
	})

	t.Run("ldflags overrides main.version", func(t *testing.T) {
		t.Parallel()
		binPath := filepath.Join(t.TempDir(), "vego-test")
		build := exec.Command("go", "build", "-ldflags", "-s -w -X main.version=9.8.7-test", "-o", binPath, ".")
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("go build failed: %v\n%s", err, string(out))
		}
		cmd := exec.Command(binPath, "version")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("vego version failed: %v\n%s", err, string(out))
		}
		if got, want := string(out), "vego 9.8.7-test\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
	})
}

func TestRenderSVGAndImplicitSubcommand(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	specPath := writeTestFile(t, dir, "chart.vl.json", sampleBarSpec)

	cases := []struct {
		name    string
		outFile string
		args    []string
	}{
		{
			name:    "explicit render subcommand",
			outFile: filepath.Join(dir, "explicit.svg"),
			args:    []string{"render", specPath, "-o", filepath.Join(dir, "explicit.svg")},
		},
		{
			name:    "implicit render spec first",
			outFile: filepath.Join(dir, "implicit.svg"),
			args:    []string{specPath, "--out", filepath.Join(dir, "implicit.svg")},
		},
		{
			name:    "implicit render flags before spec",
			outFile: filepath.Join(dir, "reordered.svg"),
			args:    []string{"-o=" + filepath.Join(dir, "reordered.svg"), "--timeout=10s", specPath},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != 0 {
				t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
			}
			raw, err := os.ReadFile(tc.outFile)
			if err != nil {
				t.Fatalf("ReadFile(%s): %v", tc.outFile, err)
			}
			svg := string(raw)
			if !strings.Contains(svg, "<svg") || !strings.Contains(svg, "Monthly Active Users") {
				t.Errorf("unexpected SVG content (len=%d)", len(raw))
			}
		})
	}
}

func TestRenderPNGScale1xVs2x(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	specPath := writeTestFile(t, dir, "chart.vl.json", sampleBarSpec)
	png1x := filepath.Join(dir, "chart-1x.png")
	png2x := filepath.Join(dir, "chart-2x.png")

	var stdout1, stderr1 bytes.Buffer
	if code := run([]string{"render", specPath, "-o", png1x, "--scale", "1"}, strings.NewReader(""), &stdout1, &stderr1); code != 0 {
		t.Fatalf("1x render failed: code=%d stderr=%q", code, stderr1.String())
	}

	// Default scale is 2.0.
	var stdout2, stderr2 bytes.Buffer
	if code := run([]string{"render", specPath, "-o", png2x}, strings.NewReader(""), &stdout2, &stderr2); code != 0 {
		t.Fatalf("2x render failed: code=%d stderr=%q", code, stderr2.String())
	}

	raw1, err := os.ReadFile(png1x)
	if err != nil {
		t.Fatalf("read 1x png: %v", err)
	}
	raw2, err := os.ReadFile(png2x)
	if err != nil {
		t.Fatalf("read 2x png: %v", err)
	}

	img1, err := png.Decode(bytes.NewReader(raw1))
	if err != nil {
		t.Fatalf("decode 1x png: %v", err)
	}
	img2, err := png.Decode(bytes.NewReader(raw2))
	if err != nil {
		t.Fatalf("decode 2x png: %v", err)
	}

	b1, b2 := img1.Bounds(), img2.Bounds()
	if b1.Dx() <= 0 || b1.Dy() <= 0 {
		t.Fatalf("invalid 1x dimensions: %dx%d", b1.Dx(), b1.Dy())
	}
	if b2.Dx() < b1.Dx()*2-2 || b2.Dx() > b1.Dx()*2+2 {
		t.Errorf("2x width = %d, want ~%d (2 * %d)", b2.Dx(), b1.Dx()*2, b1.Dx())
	}
	if b2.Dy() < b1.Dy()*2-2 || b2.Dy() > b1.Dy()*2+2 {
		t.Errorf("2x height = %d, want ~%d (2 * %d)", b2.Dy(), b1.Dy()*2, b1.Dy())
	}
}

func TestRepeatableOutSinglePassDualRender(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	specPath := writeTestFile(t, dir, "chart.vl.json", sampleBarSpec)
	svgPath := filepath.Join(dir, "out.svg")
	pngPath := filepath.Join(dir, "out.png")

	var stdout, stderr bytes.Buffer
	code := run(
		[]string{"render", specPath, "-o", svgPath, "-o", pngPath, "--scale", "2"},
		strings.NewReader(""),
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
	}

	svgBytes, err := os.ReadFile(svgPath)
	if err != nil {
		t.Fatalf("read svg: %v", err)
	}
	if !strings.Contains(string(svgBytes), "<svg") {
		t.Errorf("expected valid SVG output")
	}

	pngBytes, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatalf("read png: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(pngBytes)); err != nil {
		t.Fatalf("expected valid PNG output: %v", err)
	}
}

func TestStdinStdoutStreaming(t *testing.T) {
	t.Parallel()

	t.Run("stdin to stdout SVG", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		// Include UTF-8 BOM to verify BOM stripping on stdin.
		in := append([]byte{0xEF, 0xBB, 0xBF}, []byte(sampleBarSpec)...)
		code := run([]string{"render", "-", "-o", "-", "--format", "svg"}, bytes.NewReader(in), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		out := stdout.String()
		if !strings.HasPrefix(strings.TrimSpace(out), "<svg") {
			t.Errorf("expected raw SVG on stdout, got prefix %q", out[:min(len(out), 80)])
		}
		if strings.Contains(out, "wrote ") {
			t.Errorf("stdout should contain only raw SVG bytes, not status text")
		}
	})

	t.Run("stdin to stdout PNG", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", "-", "--out=-", "--format=png", "--scale=1"}, strings.NewReader(sampleBarSpec), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		img, err := png.Decode(bytes.NewReader(stdout.Bytes()))
		if err != nil {
			t.Fatalf("stdout is not a valid raw PNG: %v", err)
		}
		if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
			t.Fatalf("unexpected PNG dimensions: %v", img.Bounds())
		}
	})

	t.Run("ambiguous extension works with explicit format", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		specPath := writeTestFile(t, dir, "spec.vl.json", sampleBarSpec)
		outPath := filepath.Join(dir, "chart.raw")
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", specPath, "-o", outPath, "--format", "svg"}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		if !strings.Contains(string(raw), "<svg") {
			t.Errorf("expected SVG bytes in %s", outPath)
		}
	})
}

func TestLocaleFormatting(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	specPath := writeTestFile(t, dir, "chart.vl.json", sampleBarSpec)

	t.Run("pt-BR locale", func(t *testing.T) {
		t.Parallel()
		svgPath := filepath.Join(dir, "ptbr.svg")
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", specPath, "-o", svgPath, "--locale", "pt-BR"}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		raw, err := os.ReadFile(svgPath)
		if err != nil {
			t.Fatalf("read svg: %v", err)
		}
		svg := string(raw)
		for _, want := range []string{"mai/26", "ago/26", "10.000"} {
			if !strings.Contains(svg, want) {
				t.Errorf("pt-BR SVG missing %q", want)
			}
		}
	})

	t.Run("default en-US locale", func(t *testing.T) {
		t.Parallel()
		svgPath := filepath.Join(dir, "enus.svg")
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", specPath, "-o", svgPath}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		raw, err := os.ReadFile(svgPath)
		if err != nil {
			t.Fatalf("read svg: %v", err)
		}
		svg := string(raw)
		for _, want := range []string{"May/26", "Aug/26", "10,000"} {
			if !strings.Contains(svg, want) {
				t.Errorf("en-US SVG missing %q", want)
			}
		}
	})
}

func TestConfigAndThemePrecedence(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	baseCfg := writeTestFile(t, dir, "base.json", `{"background": "#112233"}`)
	themeCfg := writeTestFile(t, dir, "theme.json", `{"background": "#445566"}`)

	specNoCfg := writeTestFile(t, dir, "no-cfg.vl.json", sampleBarSpec)
	specWithCfg := writeTestFile(t, dir, "with-cfg.vl.json", `{
  "config": {"background": "#ABCDEF"},
  "data": {"values": [{"k": "A", "v": 10}, {"k": "B", "v": 20}]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "k", "type": "nominal"},
    "y": {"field": "v", "type": "quantitative"}
  }
}`)

	t.Run("later theme overrides earlier config", func(t *testing.T) {
		t.Parallel()
		outSVG := filepath.Join(dir, "layered.svg")
		var stdout, stderr bytes.Buffer
		code := run(
			[]string{"render", specNoCfg, "-o", outSVG, "--config", baseCfg, "--theme", themeCfg},
			strings.NewReader(""),
			&stdout,
			&stderr,
		)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		raw, err := os.ReadFile(outSVG)
		if err != nil {
			t.Fatalf("read svg: %v", err)
		}
		if !strings.Contains(strings.ToLower(string(raw)), "#445566") {
			t.Errorf("expected theme background #445566 in SVG")
		}
	})

	t.Run("spec.config wins over --config and --theme", func(t *testing.T) {
		t.Parallel()
		outSVG := filepath.Join(dir, "spec-wins.svg")
		var stdout, stderr bytes.Buffer
		code := run(
			[]string{"render", specWithCfg, "-o", outSVG, "--config", baseCfg, "--theme", themeCfg},
			strings.NewReader(""),
			&stdout,
			&stderr,
		)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		raw, err := os.ReadFile(outSVG)
		if err != nil {
			t.Fatalf("read svg: %v", err)
		}
		if !strings.Contains(strings.ToLower(string(raw)), "#abcdef") {
			t.Errorf("expected spec.config background #abcdef in SVG")
		}
	})
}

func TestLocalDataURLEmbeddingAndRemoteRejection(t *testing.T) {
	t.Parallel()

	t.Run("relative CSV data.url resolves against spec directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTestFile(t, dir, "data/sales.csv", "\xef\xbb\xbfregion,revenue\nNorth,420\nSouth,680\n")
		specPath := writeTestFile(t, dir, "sales.vl.json", `{
  "title": "Regional Revenue",
  "data": {"url": "data/sales.csv"},
  "mark": "bar",
  "encoding": {
    "x": {"field": "region", "type": "nominal"},
    "y": {"field": "revenue", "type": "quantitative"}
  }
}`)
		outSVG := filepath.Join(dir, "sales.svg")
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", specPath, "-o", outSVG}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		raw, err := os.ReadFile(outSVG)
		if err != nil {
			t.Fatalf("read svg: %v", err)
		}
		svg := string(raw)
		for _, want := range []string{"<svg", "North", "South"} {
			if !strings.Contains(svg, want) {
				t.Errorf("SVG missing %q", want)
			}
		}
	})

	t.Run("nested relative JSON data.url in layer resolves", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTestFile(t, dir, "points.json", `[{"k": "Alpha", "v": 15}, {"k": "Beta", "v": 30}]`)
		specPath := writeTestFile(t, dir, "layered.vl.json", `{
  "layer": [{
    "data": {"url": "./points.json"},
    "mark": "bar",
    "encoding": {
      "x": {"field": "k", "type": "nominal"},
      "y": {"field": "v", "type": "quantitative"}
    }
  }]
}`)
		outSVG := filepath.Join(dir, "layered.svg")
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", specPath, "-o", outSVG}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		raw, err := os.ReadFile(outSVG)
		if err != nil {
			t.Fatalf("read svg: %v", err)
		}
		if !strings.Contains(string(raw), "Alpha") || !strings.Contains(string(raw), "Beta") {
			t.Errorf("expected Alpha and Beta from relative JSON data.url")
		}
	})

	t.Run("remote https data.url rejected offline", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		specPath := writeTestFile(t, dir, "remote.vl.json", `{
  "data": {"url": "https://example.com/data.csv"},
  "mark": "bar",
  "encoding": {
    "x": {"field": "a", "type": "nominal"},
    "y": {"field": "b", "type": "quantitative"}
  }
}`)
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", specPath, "-o", filepath.Join(dir, "out.svg")}, strings.NewReader(""), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1 (stderr=%q)", code, stderr.String())
		}
		if !strings.Contains(strings.ToLower(stderr.String()), "offline") {
			t.Errorf("expected explicit offline error, got stderr=%q", stderr.String())
		}
	})

	t.Run("remote http data.url in nested layer rejected offline", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		specPath := writeTestFile(t, dir, "remote-layer.vl.json", `{
  "layer": [{
    "data": {"url": "http://example.com/data.json"},
    "mark": "point",
    "encoding": {
      "x": {"field": "a", "type": "quantitative"},
      "y": {"field": "b", "type": "quantitative"}
    }
  }]
}`)
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", specPath, "-o", filepath.Join(dir, "out.svg")}, strings.NewReader(""), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(strings.ToLower(stderr.String()), "offline") {
			t.Errorf("expected explicit offline error, got stderr=%q", stderr.String())
		}
	})

	t.Run("relative data.url rejected when spec comes from stdin", func(t *testing.T) {
		t.Parallel()
		spec := `{"data":{"url":"local.csv"},"mark":"bar","encoding":{"x":{"field":"a"},"y":{"field":"b"}}}`
		var stdout, stderr bytes.Buffer
		code := run([]string{"render", "-", "-o", "-", "--format", "svg"}, strings.NewReader(spec), &stdout, &stderr)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1 (stderr=%q)", code, stderr.String())
		}
		if !strings.Contains(stderr.String(), "stdin") {
			t.Errorf("expected stdin error message, got %q", stderr.String())
		}
	})
}

func TestInvalidMarkAndAtomicNoClobber(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	badSpec := writeTestFile(t, dir, "bad-mark.vl.json", `{
  "data": {"values": [{"x": 1, "y": 2}]},
  "mark": "not_a_real_mark",
  "encoding": {
    "x": {"field": "x", "type": "quantitative"},
    "y": {"field": "y", "type": "quantitative"}
  }
}`)
	outSVG := writeTestFile(t, dir, "existing.svg", "ORIGINAL_SENTINEL")

	var stdout, stderr bytes.Buffer
	code := run([]string{"render", badSpec, "-o", outSVG}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "not_a_real_mark") {
		t.Errorf("expected invalid mark error in stderr, got %q", stderr.String())
	}
	raw, err := os.ReadFile(outSVG)
	if err != nil {
		t.Fatalf("read existing.svg: %v", err)
	}
	if string(raw) != "ORIGINAL_SENTINEL" {
		t.Errorf("existing output file was clobbered: got %q", string(raw))
	}
}

func TestFontsDirAndMaxPixels(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	specPath := writeTestFile(t, dir, "chart.vl.json", sampleBarSpec)

	t.Run("max-pixels cap triggers exit 1", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		code := run(
			[]string{"render", specPath, "-o", filepath.Join(dir, "cap.png"), "--max-pixels", "100"},
			strings.NewReader(""),
			&stdout,
			&stderr,
		)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1 (stderr=%q)", code, stderr.String())
		}
	})

	t.Run("fonts-dir emits missing Outfit warning to stderr", func(t *testing.T) {
		t.Parallel()
		emptyFonts := filepath.Join(dir, "empty-fonts")
		if err := os.MkdirAll(emptyFonts, 0o755); err != nil {
			t.Fatal(err)
		}
		outfitCfg := writeTestFile(t, dir, "outfit.json", `{"font": "Outfit, Helvetica, sans-serif"}`)
		outSVG := filepath.Join(dir, "outfit.svg")
		var stdout, stderr bytes.Buffer
		code := run(
			[]string{"render", specPath, "-o", outSVG, "--config", outfitCfg, "--fonts-dir", emptyFonts},
			strings.NewReader(""),
			&stdout,
			&stderr,
		)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
		}
		if !strings.Contains(stderr.String(), "Outfit") {
			t.Errorf("expected missing Outfit warning on stderr, got %q", stderr.String())
		}
	})
}

func TestBadFlagsExit2(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	specPath := writeTestFile(t, dir, "chart.vl.json", sampleBarSpec)
	outSVG := filepath.Join(dir, "out.svg")

	cases := []struct {
		name string
		args []string
	}{
		{"unknown flag", []string{"render", specPath, "-o", outSVG, "--unknown-flag"}},
		{"missing out flag", []string{"render", specPath}},
		{"missing spec path", []string{"render", "-o", outSVG}},
		{"extra positional arg", []string{"render", specPath, "extra.json", "-o", outSVG}},
		{"missing flag value", []string{"render", specPath, "-o"}},
		{"empty out value", []string{"render", specPath, "-o", ""}},
		{"stdout without format", []string{"render", specPath, "-o", "-"}},
		{"duplicate stdout", []string{"render", specPath, "-o", "-", "-o", "-", "--format", "svg"}},
		{"ambiguous ext without format", []string{"render", specPath, "-o", filepath.Join(dir, "out.bin")}},
		{"format conflicts with ext", []string{"render", specPath, "-o", outSVG, "--format", "png"}},
		{"invalid format", []string{"render", specPath, "-o", outSVG, "--format", "jpeg"}},
		{"scale zero", []string{"render", specPath, "-o", outSVG, "--scale", "0"}},
		{"scale negative", []string{"render", specPath, "-o", outSVG, "--scale", "-2"}},
		{"scale NaN", []string{"render", specPath, "-o", outSVG, "--scale", "NaN"}},
		{"scale Inf", []string{"render", specPath, "-o", outSVG, "--scale", "Inf"}},
		{"scale non-numeric", []string{"render", specPath, "-o", outSVG, "--scale", "abc"}},
		{"unsupported locale", []string{"render", specPath, "-o", outSVG, "--locale", "fr-FR"}},
		{"max-pixels zero", []string{"render", specPath, "-o", outSVG, "--max-pixels", "0"}},
		{"max-pixels negative", []string{"render", specPath, "-o", outSVG, "--max-pixels", "-10"}},
		{"max-pixels non-int", []string{"render", specPath, "-o", outSVG, "--max-pixels", "many"}},
		{"timeout zero", []string{"render", specPath, "-o", outSVG, "--timeout", "0s"}},
		{"timeout negative", []string{"render", specPath, "-o", outSVG, "--timeout", "-5s"}},
		{"timeout invalid", []string{"render", specPath, "-o", outSVG, "--timeout", "forever"}},
		{"empty fonts-dir", []string{"render", specPath, "-o", outSVG, "--fonts-dir", ""}},
		{"empty config", []string{"render", specPath, "-o", outSVG, "--config", ""}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != 2 {
				t.Errorf("args=%v: exit code = %d, want 2 (stdout=%q stderr=%q)", tc.args, code, stdout.String(), stderr.String())
			}
			if stderr.Len() == 0 {
				t.Errorf("args=%v: expected diagnostic error on stderr", tc.args)
			}
		})
	}
}
