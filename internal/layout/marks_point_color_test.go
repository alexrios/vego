package layout

import (
	"testing"

	"github.com/alexrios/vego/internal/scene"
	"github.com/alexrios/vego/internal/spec"
)

func collectLinesAndSymbols(sc *scene.Scene) ([]*scene.Line, []*scene.Symbol) {
	var lines []*scene.Line
	var syms []*scene.Symbol
	for _, it := range collectItems(sc.Root) {
		switch v := it.(type) {
		case *scene.Line:
			if v.Class == "mark-line" {
				lines = append(lines, v)
			}
		case *scene.Symbol:
			if v.Class == "mark-symbol" {
				syms = append(syms, v)
			}
		}
	}
	return lines, syms
}

func TestLinePointOverlayColor(t *testing.T) {
	t.Parallel()

	t.Run("multi-series line with point true inherits each series color", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [
    {"x": 1, "y": 10, "s": "A"},
    {"x": 2, "y": 20, "s": "A"},
    {"x": 1, "y": 15, "s": "B"},
    {"x": 2, "y": 25, "s": "B"}
  ]},
  "mark": {"type": "line", "point": true},
  "encoding": {
    "x": {"field": "x", "type": "quantitative"},
    "y": {"field": "y", "type": "quantitative"},
    "color": {"field": "s", "type": "nominal"}
  }
}`
		sc := compileForTest(t, raw)
		lines, syms := collectLinesAndSymbols(sc)
		if len(lines) != 2 {
			t.Fatalf("got %d lines, want 2", len(lines))
		}
		if len(syms) != 4 {
			t.Fatalf("got %d symbols, want 4", len(syms))
		}
		if lines[0].Stroke == lines[1].Stroke {
			t.Fatalf("expected distinct series line strokes, both were %q", lines[0].Stroke)
		}

		// Points are emitted per series in the same order as lines (2 points per series).
		for i, want := range []string{lines[0].Stroke, lines[0].Stroke, lines[1].Stroke, lines[1].Stroke} {
			if syms[i].Stroke != want {
				t.Errorf("symbol[%d].Stroke = %q, want %q", i, syms[i].Stroke, want)
			}
		}
	})

	t.Run("multi-series line with filled point overlay inherits each series color", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [
    {"x": 1, "y": 10, "s": "A"},
    {"x": 2, "y": 20, "s": "A"},
    {"x": 1, "y": 15, "s": "B"},
    {"x": 2, "y": 25, "s": "B"}
  ]},
  "mark": {"type": "line", "point": {"filled": true}},
  "encoding": {
    "x": {"field": "x", "type": "quantitative"},
    "y": {"field": "y", "type": "quantitative"},
    "color": {"field": "s", "type": "nominal"}
  }
}`
		sc := compileForTest(t, raw)
		lines, syms := collectLinesAndSymbols(sc)
		if len(lines) != 2 {
			t.Fatalf("got %d lines, want 2", len(lines))
		}
		if len(syms) != 4 {
			t.Fatalf("got %d symbols, want 4", len(syms))
		}
		if lines[0].Stroke == lines[1].Stroke {
			t.Fatalf("expected distinct series line strokes, both were %q", lines[0].Stroke)
		}
		for i, want := range []string{lines[0].Stroke, lines[0].Stroke, lines[1].Stroke, lines[1].Stroke} {
			if syms[i].Fill != want {
				t.Errorf("symbol[%d].Fill = %q, want %q", i, syms[i].Fill, want)
			}
		}
	})

	t.Run("explicit point color overrides series color", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [
    {"x": 1, "y": 10, "s": "A"},
    {"x": 2, "y": 20, "s": "A"},
    {"x": 1, "y": 15, "s": "B"},
    {"x": 2, "y": 25, "s": "B"}
  ]},
  "mark": {"type": "line", "point": {"color": "#FF0000"}},
  "encoding": {
    "x": {"field": "x", "type": "quantitative"},
    "y": {"field": "y", "type": "quantitative"},
    "color": {"field": "s", "type": "nominal"}
  }
}`
		sc := compileForTest(t, raw)
		_, syms := collectLinesAndSymbols(sc)
		if len(syms) != 4 {
			t.Fatalf("got %d symbols, want 4", len(syms))
		}
		for i, sym := range syms {
			if sym.Stroke != "#FF0000" {
				t.Errorf("symbol[%d].Stroke = %q, want %q", i, sym.Stroke, "#FF0000")
			}
		}
	})

	t.Run("explicit point fill and stroke override series color", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [
    {"x": 1, "y": 10, "s": "A"},
    {"x": 2, "y": 20, "s": "A"},
    {"x": 1, "y": 15, "s": "B"},
    {"x": 2, "y": 25, "s": "B"}
  ]},
  "mark": {"type": "line", "point": {"filled": true, "fill": "#00FF00", "stroke": "#111111"}},
  "encoding": {
    "x": {"field": "x", "type": "quantitative"},
    "y": {"field": "y", "type": "quantitative"},
    "color": {"field": "s", "type": "nominal"}
  }
}`
		sc := compileForTest(t, raw)
		_, syms := collectLinesAndSymbols(sc)
		if len(syms) != 4 {
			t.Fatalf("got %d symbols, want 4", len(syms))
		}
		for i, sym := range syms {
			if sym.Fill != "#00FF00" {
				t.Errorf("symbol[%d].Fill = %q, want %q", i, sym.Fill, "#00FF00")
			}
			if sym.Stroke != "#111111" {
				t.Errorf("symbol[%d].Stroke = %q, want %q", i, sym.Stroke, "#111111")
			}
			if sym.StrokeWidth <= 0 {
				t.Errorf("symbol[%d].StrokeWidth = %v, want > 0", i, sym.StrokeWidth)
			}
		}
	})

	t.Run("single-series line with point true uses primary mark color", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [
    {"x": 1, "y": 10},
    {"x": 2, "y": 20}
  ]},
  "mark": {"type": "line", "point": true},
  "encoding": {
    "x": {"field": "x", "type": "quantitative"},
    "y": {"field": "y", "type": "quantitative"}
  }
}`
		sc := compileForTest(t, raw)
		lines, syms := collectLinesAndSymbols(sc)
		if len(lines) != 1 {
			t.Fatalf("got %d lines, want 1", len(lines))
		}
		if len(syms) != 2 {
			t.Fatalf("got %d symbols, want 2", len(syms))
		}
		if lines[0].Stroke != spec.DefaultMarkColor {
			t.Errorf("line.Stroke = %q, want %q", lines[0].Stroke, spec.DefaultMarkColor)
		}
		for i, sym := range syms {
			if sym.Stroke != spec.DefaultMarkColor {
				t.Errorf("symbol[%d].Stroke = %q, want %q", i, sym.Stroke, spec.DefaultMarkColor)
			}
		}
	})

	t.Run("multi-series area with point true inherits each series fill color", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [
    {"x": 1, "y": 10, "s": "A"},
    {"x": 2, "y": 20, "s": "A"},
    {"x": 1, "y": 15, "s": "B"},
    {"x": 2, "y": 25, "s": "B"}
  ]},
  "mark": {"type": "area", "point": true},
  "encoding": {
    "x": {"field": "x", "type": "quantitative"},
    "y": {"field": "y", "type": "quantitative"},
    "color": {"field": "s", "type": "nominal"}
  }
}`
		sc := compileForTest(t, raw)
		var areas []*scene.Area
		var syms []*scene.Symbol
		for _, it := range collectItems(sc.Root) {
			switch v := it.(type) {
			case *scene.Area:
				if v.Class == "mark-area" {
					areas = append(areas, v)
				}
			case *scene.Symbol:
				if v.Class == "mark-symbol" {
					syms = append(syms, v)
				}
			}
		}
		if len(areas) != 2 {
			t.Fatalf("got %d areas, want 2", len(areas))
		}
		if len(syms) != 4 {
			t.Fatalf("got %d symbols, want 4", len(syms))
		}
		if areas[0].Fill == areas[1].Fill {
			t.Fatalf("expected distinct series area fills, both were %q", areas[0].Fill)
		}
		for i, want := range []string{areas[0].Fill, areas[0].Fill, areas[1].Fill, areas[1].Fill} {
			if syms[i].Stroke != want {
				t.Errorf("symbol[%d].Stroke = %q, want %q", i, syms[i].Stroke, want)
			}
		}
	})
}
