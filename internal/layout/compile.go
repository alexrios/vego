package layout

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"time"

	"github.com/alexrios/vego/internal/expr"
	"github.com/alexrios/vego/internal/fonts"
	"github.com/alexrios/vego/internal/format"
	"github.com/alexrios/vego/internal/scene"
	"github.com/alexrios/vego/internal/spec"
)

// CompileOptions configures Vega-Lite to Scenegraph compilation.
type CompileOptions struct {
	Fonts            *fonts.Registry
	FormatLocale     format.FormatLocale
	TimeFormatLocale format.TimeFormatLocale
}

// Compile compiles a validated Vega-Lite v5 *spec.Spec into a typed *scene.Scene.
func Compile(ctx context.Context, s *spec.Spec, opts CompileOptions) (*scene.Scene, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if s == nil {
		return nil, fmt.Errorf("vego: nil specification")
	}
	cfg := s.Config
	if cfg == nil {
		cfg = spec.DefaultConfig()
	}

	freg := opts.Fonts
	if freg == nil {
		var err error
		freg, err = fonts.NewEmbeddedRegistry()
		if err != nil {
			return nil, fmt.Errorf("vego: init embedded fonts: %w", err)
		}
	}

	numLoc := opts.FormatLocale
	if numLoc.Decimal == "" {
		numLoc = format.EnUSFormat()
	}
	timeLoc := opts.TimeFormatLocale
	if timeLoc.Months[0] == "" {
		timeLoc = format.EnUSTimeFormat()
	}

	vars := make(map[string]any, len(s.Params))
	for _, p := range s.Params {
		if p.Name == "" {
			continue
		}
		if p.Value.Set {
			if v, err := p.Value.Decode(); err == nil {
				vars[p.Name] = v
			}
		}
	}

	env := expr.Env{
		Vars:         vars,
		FormatLocale: numLoc,
		TimeLocale:   timeLoc,
		Location:     time.Local,
	}

	c := &compiler{
		cfg:      cfg,
		datasets: s.Datasets,
		fonts:    freg,
		numLoc:   numLoc,
		timeLoc:  timeLoc,
		env:      env,
	}

	body, err := c.compileView(s, nil, nil, true)
	if err != nil {
		return nil, err
	}

	// Attach top-level title & subtitle.
	finalBox := body
	if s.Title != nil && !s.Title.Null && (len(s.Title.Text) > 0 || len(s.Title.Subtitle) > 0) {
		finalBox = c.wrapWithTitle(body, s.Title)
	}

	// Resolve outer padding.
	pad := scene.Padding{Top: 5, Right: 5, Bottom: 5, Left: 5}
	if s.Padding != nil && s.Padding.Set {
		pad = scene.Padding{
			Top:    s.Padding.Top,
			Right:  s.Padding.Right,
			Bottom: s.Padding.Bottom,
			Left:   s.Padding.Left,
		}
	} else if cfg.Padding != nil && cfg.Padding.Set {
		pad = scene.Padding{
			Top:    cfg.Padding.Top,
			Right:  cfg.Padding.Right,
			Bottom: cfg.Padding.Bottom,
			Left:   cfg.Padding.Left,
		}
	}

	bg := cmp.Or(s.Background, cfg.Background, spec.DefaultBackground)

	w := math.Ceil(max(1, finalBox.width))
	h := math.Ceil(max(1, finalBox.height))

	return &scene.Scene{
		Width:      w,
		Height:     h,
		Background: bg,
		Padding:    pad,
		Gradients:  c.sceneGradients,
		Root:       finalBox.group,
	}, nil
}
