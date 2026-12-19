package vego

import (
	"encoding/json/v2"
	"fmt"
)

// OutputFormat selects which output artifacts RenderVegaLite produces.
type OutputFormat int

const (
	// FormatSVG renders only SVG bytes.
	FormatSVG OutputFormat = iota + 1
	// FormatPNG renders only PNG bytes.
	FormatPNG
	// FormatBoth renders both SVG and PNG from the same compiled scenegraph in a single pass.
	FormatBoth
)

// Result holds the outputs of RenderVegaLite.
type Result struct {
	SVG      []byte
	PNG      []byte
	Width    float64
	Height   float64
	Warnings []string
}

type renderOptions struct {
	format           OutputFormat
	scale            float64
	configLayers     []map[string]any
	configErr        error
	formatLocale     FormatLocale
	timeFormatLocale TimeFormatLocale
	fontsDir         string
	maxPixels        int64
}

func defaultRenderOptions() renderOptions {
	loc := EnUS()
	return renderOptions{
		format:           FormatSVG,
		scale:            1,
		formatLocale:     loc.Format,
		timeFormatLocale: loc.Time,
	}
}

// Option configures RenderVegaLite.
type Option func(*renderOptions)

// WithFormat selects SVG, PNG, or both outputs.
func WithFormat(format OutputFormat) Option {
	return func(o *renderOptions) {
		o.format = format
	}
}

// WithScale sets the raster scale factor for PNG output (must be > 0, default 1).
func WithScale(scale float64) Option {
	return func(o *renderOptions) {
		o.scale = scale
	}
}

// WithConfig adds a base Vega-Lite config layer (e.g. a theme) merged beneath spec.config.
// Multiple WithConfig calls apply in order; spec.config always has highest precedence.
func WithConfig(cfg map[string]any) Option {
	return func(o *renderOptions) {
		if len(cfg) > 0 {
			o.configLayers = append(o.configLayers, cfg)
		}
	}
}

// WithConfigJSON parses a JSON object config layer and merges it beneath spec.config.
func WithConfigJSON(raw []byte) Option {
	return func(o *renderOptions) {
		if len(raw) == 0 {
			return
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			o.configErr = fmt.Errorf("vego: parse WithConfigJSON: %w", err)
			return
		}
		if len(m) > 0 {
			o.configLayers = append(o.configLayers, m)
		}
	}
}

// WithFormatLocale configures d3-format number formatting (decimal, thousands, currency).
func WithFormatLocale(locale FormatLocale) Option {
	return func(o *renderOptions) {
		o.formatLocale = locale
	}
}

// WithTimeFormatLocale configures d3-time-format date/time formatting and parsing.
func WithTimeFormatLocale(locale TimeFormatLocale) Option {
	return func(o *renderOptions) {
		o.timeFormatLocale = locale
	}
}

// WithFontsDir overrides the directory scanned for external font files (e.g. Outfit).
func WithFontsDir(dir string) Option {
	return func(o *renderOptions) {
		o.fontsDir = dir
	}
}

// WithMaxPixels caps the maximum total pixels allowed for PNG rasterization.
func WithMaxPixels(maxPixels int64) Option {
	return func(o *renderOptions) {
		o.maxPixels = maxPixels
	}
}
