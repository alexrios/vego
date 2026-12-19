// Package vego renders Vega-Lite v5 specifications directly to SVG and PNG in pure Go (CGO_ENABLED=0).
package vego

import (
	"context"
	"fmt"
	"math"

	"github.com/alexrios/vego/internal/fonts"
	"github.com/alexrios/vego/internal/layout"
	"github.com/alexrios/vego/internal/render"
	"github.com/alexrios/vego/internal/spec"
)

// RenderVegaLite parses, validates, compiles, and renders a Vega-Lite v5 JSON
// specification into SVG and/or PNG in a single pure-Go pass.
func RenderVegaLite(ctx context.Context, specJSON []byte, opts ...Option) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	o := defaultRenderOptions()
	for _, fn := range opts {
		if fn != nil {
			fn(&o)
		}
	}
	if o.configErr != nil {
		return nil, o.configErr
	}
	if o.scale <= 0 || math.IsNaN(o.scale) || math.IsInf(o.scale, 0) {
		return nil, fmt.Errorf("vego: scale must be a positive finite number, got %v", o.scale)
	}
	switch o.format {
	case FormatSVG, FormatPNG, FormatBoth:
	default:
		return nil, fmt.Errorf("vego: invalid output format %d", o.format)
	}

	parsed, err := spec.Parse(specJSON, o.configLayers...)
	if err != nil {
		return nil, err
	}

	freg, err := fonts.NewRegistry(o.fontsDir)
	if err != nil {
		return nil, fmt.Errorf("vego: initialize fonts: %w", err)
	}

	var warnings []string
	if w := freg.CheckFontWarning(parsed.Config.Font); w != "" {
		warnings = append(warnings, w)
	}

	sc, err := layout.Compile(ctx, parsed, layout.CompileOptions{
		Fonts:            freg,
		FormatLocale:     o.formatLocale,
		TimeFormatLocale: o.timeFormatLocale,
	})
	if err != nil {
		return nil, err
	}

	res := &Result{
		Width:    sc.TotalWidth(),
		Height:   sc.TotalHeight(),
		Warnings: warnings,
	}

	if o.format == FormatSVG || o.format == FormatBoth {
		svgBytes, err := render.RenderSVG(ctx, sc, render.Options{
			Scale: 1.0,
			Fonts: freg,
		})
		if err != nil {
			return nil, fmt.Errorf("vego: render SVG: %w", err)
		}
		res.SVG = svgBytes
	}

	if o.format == FormatPNG || o.format == FormatBoth {
		pngOpts := render.Options{
			Scale: o.scale,
			Fonts: freg,
		}
		if o.maxPixels > 0 {
			pngOpts.MaxPixels = int(o.maxPixels)
		}
		pngBytes, err := render.RenderPNG(ctx, sc, pngOpts)
		if err != nil {
			return nil, fmt.Errorf("vego: render PNG: %w", err)
		}
		res.PNG = pngBytes
	}

	return res, nil
}
