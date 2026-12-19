// Package render provides deterministic, single-pass SVG 1.1 and pure-Go PNG
// renderers operating on the exact same *scene.Scene scenegraph IR.
package render

import (
	"fmt"
	"math"

	"github.com/alexrios/vego/internal/fonts"
)

// Hard safety caps on PNG rasterization dimensions to prevent accidental OOM.
const (
	MaxWidth  = 16384
	MaxHeight = 16384
	MaxPixels = 64_000_000 // ~256 MB RGBA buffer
)

// Options controls SVG and PNG rendering behavior.
type Options struct {
	// Scale multiplies scene pixel dimensions during PNG rasterization (default 1.0).
	// Also optionally scales SVG outer width/height if > 0; viewBox remains in scene units.
	Scale float64

	// MaxWidth, MaxHeight, and MaxPixels override the default safety caps when > 0
	// (values above the package hard constants are clamped to the hard constants).
	MaxWidth  int
	MaxHeight int
	MaxPixels int

	// Fonts provides font resolution and exact text measurement/truncation.
	// If nil, an embedded-only fallback registry is created automatically.
	Fonts *fonts.Registry
}

func (o Options) effectiveScale() float64 {
	if o.Scale <= 0 || math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) {
		return 1.0
	}
	return o.Scale
}

func (o Options) effectiveLimits() (maxW, maxH, maxPx int) {
	maxW = MaxWidth
	if o.MaxWidth > 0 && o.MaxWidth < maxW {
		maxW = o.MaxWidth
	}
	maxH = MaxHeight
	if o.MaxHeight > 0 && o.MaxHeight < maxH {
		maxH = o.MaxHeight
	}
	maxPx = MaxPixels
	if o.MaxPixels > 0 && o.MaxPixels < maxPx {
		maxPx = o.MaxPixels
	}
	return maxW, maxH, maxPx
}

func (o Options) resolveFonts() (*fonts.Registry, error) {
	if o.Fonts != nil {
		return o.Fonts, nil
	}
	return fonts.NewEmbeddedRegistry()
}

// ValidateDimensions computes the integer pixel dimensions (pxW, pxH) for a scene of
// size (width, height) at opts.Scale and enforces MaxWidth, MaxHeight, and MaxPixels.
func ValidateDimensions(width, height float64, opts Options) (pxW, pxH int, err error) {
	if math.IsNaN(width) || math.IsInf(width, 0) || math.IsNaN(height) || math.IsInf(height, 0) {
		return 0, 0, fmt.Errorf("invalid non-finite scene dimensions: %v x %v", width, height)
	}
	scale := opts.effectiveScale()
	w := math.Ceil(width * scale)
	h := math.Ceil(height * scale)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}

	maxW, maxH, maxPx := opts.effectiveLimits()
	if w > float64(maxW) {
		return 0, 0, fmt.Errorf("render width %.0f exceeds maximum %d", w, maxW)
	}
	if h > float64(maxH) {
		return 0, 0, fmt.Errorf("render height %.0f exceeds maximum %d", h, maxH)
	}
	pxW, pxH = int(w), int(h)
	if int64(pxW)*int64(pxH) > int64(maxPx) {
		return 0, 0, fmt.Errorf("render pixel count %d (%dx%d) exceeds maximum %d", int64(pxW)*int64(pxH), pxW, pxH, maxPx)
	}
	return pxW, pxH, nil
}
