package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/alexrios/vego"
)

const (
	stdioPath      = "-"
	defaultScale   = 2.0
	defaultTimeout = 30 * time.Second
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

const renderUsageText = `Usage:
  vego render <spec.vl.json|-> -o <out.svg|out.png|-> [-o <out2> ...] [flags]
  vego <spec.vl.json|-> -o <out.svg|out.png|-> [-o <out2> ...] [flags]

Render a Vega-Lite v5 specification offline to SVG and/or PNG in a single pass.
Pass "-" as the spec path to read JSON from stdin, and "-o -" to write raw
output bytes to stdout (requires --format).

Flags:
  -o, --out FILE|'-'       Output file (.svg or .png) or "-" for stdout (repeatable)
      --format svg|png     Explicit output format (required for "-o -" or ambiguous extensions)
      --scale FLOAT        PNG rasterization scale factor (positive finite float, default 2)
      --config FILE        JSON config layer merged under spec.config (repeatable, spec wins)
      --theme FILE         Alias for --config (repeatable, applied in flag order)
      --locale LOCALE      Number and time formatting locale: en-US or pt-BR (default en-US)
      --fonts-dir DIR      Optional directory override for local font discovery
      --max-pixels INT     Optional maximum total pixel cap for PNG rasterization
      --timeout DURATION   Render timeout (e.g. 30s, 500ms; default 30s)
  -h, --help               Show this help

Examples:
  vego render chart.vl.json -o chart.svg
  vego render chart.vl.json -o chart.svg -o chart.png --scale 2 --locale pt-BR
  vego chart.vl.json -o chart.png --theme theme.json
  cat chart.vl.json | vego render - -o - --format svg > chart.svg

Exit codes:
  0  Success
  1  Spec, rendering, or I/O error
  2  CLI usage or flag error
`

type renderOptions struct {
	specPath    string
	outPaths    []string
	format      string
	scale       float64
	configPaths []string
	locale      string
	fontsDir    string
	maxPixels   int64
	timeout     time.Duration
	help        bool
}

type outputTarget struct {
	path   string
	format vego.OutputFormat
}

func runRender(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseRenderArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vego: %v\n", err)
		return 2
	}
	if opts.help {
		_, _ = io.WriteString(stdout, renderUsageText)
		return 0
	}

	targets, combinedFormat, usesStdout, err := resolveOutputTargets(opts.outPaths, opts.format)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vego: %v\n", err)
		return 2
	}

	var specRaw []byte
	var specBaseDir string
	if opts.specPath == stdioPath {
		if stdin == nil {
			_, _ = fmt.Fprintln(stderr, "vego: stdin is not available")
			return 1
		}
		specRaw, err = io.ReadAll(stdin)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "vego: read stdin: %v\n", err)
			return 1
		}
	} else {
		absSpecPath, err := filepath.Abs(opts.specPath)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "vego: resolve spec path %q: %v\n", opts.specPath, err)
			return 1
		}
		specBaseDir = filepath.Dir(absSpecPath)
		specRaw, err = os.ReadFile(absSpecPath)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "vego: read spec %q: %v\n", opts.specPath, err)
			return 1
		}
	}
	specRaw = bytes.TrimPrefix(specRaw, utf8BOM)

	specBytes, err := prepareSpecJSON(specRaw, opts.specPath, specBaseDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vego: %v\n", err)
		return 1
	}

	vegoOpts := make([]vego.Option, 0, len(opts.configPaths)+6)
	vegoOpts = append(vegoOpts,
		vego.WithFormat(combinedFormat),
		vego.WithScale(opts.scale),
	)

	if opts.locale == "pt-BR" {
		vegoOpts = append(vegoOpts,
			vego.WithFormatLocale(vego.PtBRFormat()),
			vego.WithTimeFormatLocale(vego.PtBRTimeFormat()),
		)
	} else {
		vegoOpts = append(vegoOpts,
			vego.WithFormatLocale(vego.EnUSFormat()),
			vego.WithTimeFormatLocale(vego.EnUSTimeFormat()),
		)
	}

	if opts.fontsDir != "" {
		vegoOpts = append(vegoOpts, vego.WithFontsDir(opts.fontsDir))
	}
	if opts.maxPixels > 0 {
		vegoOpts = append(vegoOpts, vego.WithMaxPixels(opts.maxPixels))
	}

	for _, cfgPath := range opts.configPaths {
		cfgRaw, err := os.ReadFile(cfgPath)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "vego: read config %q: %v\n", cfgPath, err)
			return 1
		}
		cfgObj, err := unmarshalObject(bytes.TrimPrefix(cfgRaw, utf8BOM))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "vego: parse config %q: %v\n", cfgPath, err)
			return 1
		}
		vegoOpts = append(vegoOpts, vego.WithConfig(cfgObj))
	}

	ctx, cancel := context.WithTimeout(context.Background(), opts.timeout)
	defer cancel()

	res, err := vego.RenderVegaLite(ctx, specBytes, vegoOpts...)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			_, _ = fmt.Fprintf(stderr, "vego: rendering timed out after %s\n", opts.timeout)
			return 1
		}
		_, _ = fmt.Fprintf(stderr, "vego: %v\n", err)
		return 1
	}

	for _, w := range res.Warnings {
		if w != "" {
			_, _ = fmt.Fprintln(stderr, w)
		}
	}

	for _, target := range targets {
		var data []byte
		if target.format == vego.FormatSVG {
			data = res.SVG
		} else {
			data = res.PNG
		}
		if target.path == stdioPath {
			if _, err := stdout.Write(data); err != nil {
				if errors.Is(err, syscall.EPIPE) {
					return 0
				}
				_, _ = fmt.Fprintf(stderr, "vego: write stdout: %v\n", err)
				return 1
			}
			continue
		}
		if err := writeFileAtomic(target.path, data); err != nil {
			_, _ = fmt.Fprintf(stderr, "vego: write %q: %v\n", target.path, err)
			return 1
		}
	}

	if !usesStdout {
		for _, target := range targets {
			if _, err := fmt.Fprintf(stdout, "wrote %s\n", filepath.Clean(target.path)); err != nil {
				if errors.Is(err, syscall.EPIPE) {
					return 0
				}
				return 1
			}
		}
	}

	return 0
}

func parseRenderArgs(args []string) (renderOptions, error) {
	opts := renderOptions{
		scale:   defaultScale,
		locale:  "en-US",
		timeout: defaultTimeout,
	}
	var positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == stdioPath {
			positional = append(positional, arg)
			continue
		}

		name, val, hasEq := strings.Cut(arg, "=")
		nextVal := func() (string, error) {
			if hasEq {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag %s requires a value", name)
			}
			i++
			return args[i], nil
		}

		switch name {
		case "-h", "--help":
			opts.help = true
			return opts, nil
		case "-o", "--out":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			if strings.TrimSpace(v) == "" {
				return renderOptions{}, errors.New("flag -o / --out cannot be empty")
			}
			opts.outPaths = append(opts.outPaths, v)
		case "--format":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "svg":
				opts.format = "svg"
			case "png":
				opts.format = "png"
			default:
				return renderOptions{}, fmt.Errorf("invalid --format %q: expected svg or png", v)
			}
		case "--scale":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
				return renderOptions{}, fmt.Errorf("invalid --scale %q: expected a positive finite number", v)
			}
			opts.scale = f
		case "--config", "--theme":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			if strings.TrimSpace(v) == "" {
				return renderOptions{}, fmt.Errorf("flag %s cannot be empty", name)
			}
			opts.configPaths = append(opts.configPaths, v)
		case "--locale":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "en-us":
				opts.locale = "en-US"
			case "pt-br":
				opts.locale = "pt-BR"
			default:
				return renderOptions{}, fmt.Errorf("unsupported --locale %q: expected en-US or pt-BR", v)
			}
		case "--fonts-dir":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			if strings.TrimSpace(v) == "" {
				return renderOptions{}, errors.New("flag --fonts-dir cannot be empty")
			}
			opts.fontsDir = v
		case "--max-pixels":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil || n <= 0 {
				return renderOptions{}, fmt.Errorf("invalid --max-pixels %q: expected a positive integer", v)
			}
			opts.maxPixels = n
		case "--timeout":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			d, err := time.ParseDuration(strings.TrimSpace(v))
			if err != nil || d <= 0 {
				return renderOptions{}, fmt.Errorf("invalid --timeout %q: expected a positive duration (e.g. 30s)", v)
			}
			opts.timeout = d
		default:
			return renderOptions{}, fmt.Errorf("unknown flag: %s", name)
		}
	}

	if len(positional) == 0 {
		return renderOptions{}, errors.New("missing input spec file (pass a .vl.json path or \"-\" for stdin)")
	}
	if len(positional) > 1 {
		return renderOptions{}, fmt.Errorf("unexpected positional arguments: %v", positional[1:])
	}
	if len(opts.outPaths) == 0 {
		return renderOptions{}, errors.New("missing required flag: -o / --out")
	}

	opts.specPath = positional[0]
	return opts, nil
}

func resolveOutputTargets(outPaths []string, explicitFormat string) ([]outputTarget, vego.OutputFormat, bool, error) {
	var explicit vego.OutputFormat
	switch explicitFormat {
	case "svg":
		explicit = vego.FormatSVG
	case "png":
		explicit = vego.FormatPNG
	}

	targets := make([]outputTarget, 0, len(outPaths))
	var needSVG, needPNG, usesStdout, usedExplicit bool

	for _, outPath := range outPaths {
		if outPath == stdioPath {
			if usesStdout {
				return nil, 0, false, errors.New("cannot specify -o - more than once")
			}
			if explicit == 0 {
				return nil, 0, false, errors.New("--format (svg or png) is required when writing to stdout (-)")
			}
			usesStdout = true
			usedExplicit = true
			targets = append(targets, outputTarget{path: outPath, format: explicit})
			if explicit == vego.FormatSVG {
				needSVG = true
			} else {
				needPNG = true
			}
			continue
		}

		var inferred vego.OutputFormat
		switch strings.ToLower(filepath.Ext(outPath)) {
		case ".svg":
			inferred = vego.FormatSVG
		case ".png":
			inferred = vego.FormatPNG
		}

		if inferred == 0 {
			if explicit == 0 {
				return nil, 0, false, fmt.Errorf("cannot infer format for %q; use a .svg/.png extension or pass --format", outPath)
			}
			usedExplicit = true
			targets = append(targets, outputTarget{path: outPath, format: explicit})
			if explicit == vego.FormatSVG {
				needSVG = true
			} else {
				needPNG = true
			}
			continue
		}

		targets = append(targets, outputTarget{path: outPath, format: inferred})
		if inferred == vego.FormatSVG {
			needSVG = true
		} else {
			needPNG = true
		}
	}

	// If --format was passed even though every output had an explicit extension,
	// fail fast when it contradicts any output's extension.
	if explicit != 0 && !usedExplicit {
		for _, t := range targets {
			if t.format != explicit {
				return nil, 0, false, fmt.Errorf("--format %s does not match output %q", explicitFormat, t.path)
			}
		}
	}

	var combined vego.OutputFormat
	switch {
	case needSVG && needPNG:
		combined = vego.FormatBoth
	case needPNG:
		combined = vego.FormatPNG
	default:
		combined = vego.FormatSVG
	}

	return targets, combined, usesStdout, nil
}

func prepareSpecJSON(specRaw []byte, specPath, baseDir string) ([]byte, error) {
	if len(bytes.TrimSpace(specRaw)) == 0 {
		return nil, fmt.Errorf("empty specification from %s", inputLabel(specPath))
	}
	specObj, err := unmarshalObject(specRaw)
	if err != nil {
		return nil, fmt.Errorf("parse spec JSON from %s: %w", inputLabel(specPath), err)
	}
	modified, err := embedLocalData(specObj, specPath == stdioPath, baseDir)
	if err != nil {
		return nil, err
	}
	if !modified {
		return specRaw, nil
	}
	out, err := json.Marshal(specObj)
	if err != nil {
		return nil, fmt.Errorf("serialize prepared spec: %w", err)
	}
	return out, nil
}

func inputLabel(path string) string {
	if path == stdioPath {
		return "stdin"
	}
	return path
}

func unmarshalObject(raw []byte) (map[string]any, error) {
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, errors.New("JSON root must be an object")
	}
	return obj, nil
}

func isRemoteURL(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "//") {
		return true
	}
	return strings.Contains(trimmed, "://")
}

func embedLocalData(node map[string]any, fromStdin bool, baseDir string) (bool, error) {
	modified := false

	for _, key := range []string{"layer", "concat", "hconcat", "vconcat"} {
		arr, ok := node[key].([]any)
		if !ok {
			continue
		}
		for _, item := range arr {
			sub, ok := item.(map[string]any)
			if !ok {
				continue
			}
			changed, err := embedLocalData(sub, fromStdin, baseDir)
			if err != nil {
				return false, err
			}
			if changed {
				modified = true
			}
		}
	}

	if sub, ok := node["spec"].(map[string]any); ok {
		changed, err := embedLocalData(sub, fromStdin, baseDir)
		if err != nil {
			return false, err
		}
		if changed {
			modified = true
		}
	}

	if transforms, ok := node["transform"].([]any); ok {
		for _, item := range transforms {
			tr, ok := item.(map[string]any)
			if !ok {
				continue
			}
			from, ok := tr["from"].(map[string]any)
			if !ok {
				continue
			}
			changed, err := resolveDataMap(from, fromStdin, baseDir)
			if err != nil {
				return false, err
			}
			if changed {
				modified = true
			}
		}
	}

	changed, err := resolveDataMap(node, fromStdin, baseDir)
	if err != nil {
		return false, err
	}
	if changed {
		modified = true
	}

	return modified, nil
}

func resolveDataMap(container map[string]any, fromStdin bool, baseDir string) (bool, error) {
	dataMap, ok := container["data"].(map[string]any)
	if !ok {
		return false, nil
	}
	rawURL, ok := dataMap["url"].(string)
	if !ok || strings.TrimSpace(rawURL) == "" {
		return false, nil
	}

	if isRemoteURL(rawURL) {
		return false, fmt.Errorf("remote data.url %q is not allowed: vego runs strictly offline", rawURL)
	}
	if fromStdin {
		return false, fmt.Errorf("local data.url %q cannot be resolved when reading spec from stdin", rawURL)
	}

	resolved := rawURL
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(baseDir, resolved)
	}
	resolved = filepath.Clean(resolved)
	if abs, err := filepath.Abs(resolved); err == nil {
		resolved = abs
	}

	if _, err := os.Stat(resolved); err != nil {
		return false, fmt.Errorf("local data.url %q not found (%s)", rawURL, resolved)
	}

	fmtType := ""
	if fmtMap, ok := dataMap["format"].(map[string]any); ok {
		fmtType, _ = fmtMap["type"].(string)
	}
	ext := strings.ToLower(filepath.Ext(resolved))

	isCSV := ext == ".csv" || strings.EqualFold(fmtType, "csv")
	isJSON := ext == ".json" || strings.EqualFold(fmtType, "json")
	if !isCSV && !isJSON {
		return false, fmt.Errorf("unsupported local data.url format for %q: only .csv and .json are supported", rawURL)
	}

	var values any
	if isCSV {
		rows, err := readCSVAsMaps(resolved)
		if err != nil {
			return false, fmt.Errorf("read CSV data.url %q: %w", rawURL, err)
		}
		values = rows
	} else {
		raw, err := os.ReadFile(resolved)
		if err != nil {
			return false, fmt.Errorf("read JSON data.url %q: %w", rawURL, err)
		}
		raw = bytes.TrimPrefix(raw, utf8BOM)
		if err := json.Unmarshal(raw, &values); err != nil {
			return false, fmt.Errorf("parse JSON data.url %q: %w", rawURL, err)
		}
	}

	newData := map[string]any{
		"values": values,
	}
	if rawFmt, hasFmt := dataMap["format"]; hasFmt {
		if isCSV {
			if fmtMap, ok := rawFmt.(map[string]any); ok {
				cleaned := make(map[string]any, len(fmtMap))
				for k, v := range fmtMap {
					if k == "type" {
						if tStr, _ := v.(string); strings.EqualFold(tStr, "csv") {
							continue
						}
					}
					cleaned[k] = v
				}
				if len(cleaned) > 0 {
					newData["format"] = cleaned
				}
			} else if rawFmt != nil {
				newData["format"] = rawFmt
			}
		} else {
			newData["format"] = rawFmt
		}
	}

	container["data"] = newData
	return true, nil
}

func readCSVAsMaps(path string) ([]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, utf8BOM)

	reader := csv.NewReader(bytes.NewReader(raw))
	reader.FieldsPerRecord = -1

	headers, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return []any{}, nil
	}
	if err != nil {
		return nil, err
	}

	rows := make([]any, 0)
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		row := make(map[string]any, len(headers))
		for i, h := range headers {
			if i < len(rec) {
				row[h] = rec[i]
			} else {
				row[h] = nil
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// writeFileAtomic writes data to path via a temp file in the same directory and
// renames it into place so write failures never clobber an existing target.
// Non-regular existing files (such as /dev/null) are written directly.
func writeFileAtomic(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		if !info.Mode().IsRegular() {
			return os.WriteFile(path, data, mode)
		}
		mode = info.Mode().Perm()
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".vego-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
