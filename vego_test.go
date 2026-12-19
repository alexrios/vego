package vego_test

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexrios/vego"
)

func TestRenderVegaLitePublicAPI(t *testing.T) {
	t.Parallel()

	specJSON := []byte(`{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {
    "text": "MAU cresceu 13% entre março e agosto",
    "subtitle": "Usuários ativos por mês. Fonte: analytics.mau, 08/09/2026"
  },
  "data": {
    "values": [
      {"mes": "2026-03-01", "mau": 10000},
      {"mes": "2026-04-01", "mau": 10400},
      {"mes": "2026-05-01", "mau": 10735},
      {"mes": "2026-06-01", "mau": 10900},
      {"mes": "2026-07-01", "mau": 11120},
      {"mes": "2026-08-01", "mau": 11300}
    ],
    "format": {"parse": {"mes": "date:'%Y-%m-%d'"}}
  },
  "mark": "bar",
  "encoding": {
    "x": {
      "field": "mes",
      "type": "ordinal",
      "timeUnit": "yearmonth",
      "axis": {"title": null, "format": "%b/%y"}
    },
    "y": {
      "field": "mau",
      "type": "quantitative",
      "axis": {"title": "Usuários ativos (un)", "format": ",.0f"}
    }
  }
}`)

	t.Run("FormatBoth with pt-BR locale and 2x scale", func(t *testing.T) {
		t.Parallel()
		res, err := vego.RenderVegaLite(
			context.Background(),
			specJSON,
			vego.WithFormat(vego.FormatBoth),
			vego.WithScale(2),
			vego.WithFormatLocale(vego.PtBRFormat()),
			vego.WithTimeFormatLocale(vego.PtBRTimeFormat()),
		)
		if err != nil {
			t.Fatalf("RenderVegaLite: %v", err)
		}
		svg := string(res.SVG)
		for _, want := range []string{"<svg", "mai/26", "ago/26", "10.000"} {
			if !strings.Contains(svg, want) {
				t.Errorf("SVG missing %q", want)
			}
		}
		img, err := png.Decode(bytes.NewReader(res.PNG))
		if err != nil {
			t.Fatalf("png.Decode: %v", err)
		}
		if img.Bounds().Dx() < 600 || img.Bounds().Dy() < 400 {
			t.Fatalf("expected 2x PNG >= 600x400, got %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
		}
	})

	t.Run("missing Outfit warning with custom empty fontsDir", func(t *testing.T) {
		t.Parallel()
		emptyDir := filepath.Join(t.TempDir(), "empty-fonts")
		if err := os.MkdirAll(emptyDir, 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := vego.RenderVegaLite(
			context.Background(),
			specJSON,
			vego.WithFormat(vego.FormatSVG),
			vego.WithConfig(map[string]any{"font": "Outfit, Helvetica, Arial, sans-serif"}),
			vego.WithFontsDir(emptyDir),
		)
		if err != nil {
			t.Fatalf("RenderVegaLite: %v", err)
		}
		wantWarn := "aviso: Outfit não encontrada em ~/Library/Fonts; o render cai para Helvetica/Arial"
		found := false
		for _, w := range res.Warnings {
			if w == wantWarn {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected missing Outfit warning %q, got %v", wantWarn, res.Warnings)
		}
	})

	t.Run("invalid mark, maxPixels cap, and canceled context fail cleanly", func(t *testing.T) {
		t.Parallel()
		if _, err := vego.RenderVegaLite(context.Background(), []byte(`{"mark":"not_a_real_mark","data":{"values":[{"x":1}]}}`)); err == nil || !strings.Contains(err.Error(), "not_a_real_mark") {
			t.Errorf("expected unknown mark error, got %v", err)
		}
		if _, err := vego.RenderVegaLite(context.Background(), specJSON, vego.WithFormat(vego.FormatPNG), vego.WithMaxPixels(100)); err == nil {
			t.Errorf("expected MaxPixels error, got nil")
		}
		if _, err := vego.RenderVegaLite(context.Background(), specJSON, vego.WithScale(0)); err == nil {
			t.Errorf("expected invalid scale error, got nil")
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := vego.RenderVegaLite(ctx, specJSON); err == nil {
			t.Errorf("expected canceled context error, got nil")
		}
	})

	t.Run("mark aria-label formats values with active pt-BR locale", func(t *testing.T) {
		t.Parallel()
		spec := []byte(`{
  "title": "Spec vence config do tema",
  "config": {"background": "#ABCDEF"},
  "layer": [{
    "data": {"values": [{"k": "A", "v": 12.5}, {"k": "B", "v": 25.0}]},
    "mark": "bar",
    "encoding": {
      "x": {"field": "k", "type": "nominal"},
      "y": {"field": "v", "type": "quantitative", "axis": {"format": ",.1f"}}
    }
  }]
}`)
		res, err := vego.RenderVegaLite(
			context.Background(),
			spec,
			vego.WithFormat(vego.FormatSVG),
			vego.WithFormatLocale(vego.PtBRFormat()),
			vego.WithTimeFormatLocale(vego.PtBRTimeFormat()),
		)
		if err != nil {
			t.Fatalf("RenderVegaLite: %v", err)
		}
		svg := string(res.SVG)
		if !strings.Contains(svg, `aria-label="k: A; v: 12,5"`) {
			t.Errorf("expected pt-BR aria-label with '12,5' in SVG")
		}
	})
}
