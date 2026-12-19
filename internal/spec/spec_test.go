package spec

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCanonicalMAUSpecAndThemeCascade(t *testing.T) {
	t.Parallel()

	raw := `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {
    "text": "MAU cresceu 13% entre março e agosto",
    "subtitle": "Usuários ativos por mês. Fonte: analytics.mau, 08/09/2026"
  },
  "data": {"url": "mau.csv", "format": {"parse": {"mes": "date:'%Y-%m-%d'"}}},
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
}`
	themeJSON := `{
  "background": "#FFFFFF",
  "font": "Inter, Helvetica, Arial, sans-serif",
  "padding": 16,
  "view": {"stroke": null, "continuousWidth": 520, "continuousHeight": 300, "step": 44},
  "axis": {"labelColor": "#4B5563", "gridDash": [2, 2], "labelAngle": 0},
  "axisX": {"grid": false},
  "axisY": {"domain": false, "ticks": false, "grid": true},
  "bar": {"color": "#0072B2", "cornerRadiusEnd": 3, "binSpacing": 1},
  "scale": {"barBandPaddingInner": 0.25},
  "range": {"category": ["#0072B2", "#D55E00", "#009E73"]}
}`
	var themeMap map[string]any
	if err := json.Unmarshal([]byte(themeJSON), &themeMap); err != nil {
		t.Fatalf("unmarshal theme: %v", err)
	}

	s, err := Parse([]byte(raw), themeMap)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if s.Title == nil || len(s.Title.Text) != 1 || s.Title.Text[0] != "MAU cresceu 13% entre março e agosto" {
		t.Fatalf("unexpected title: %+v", s.Title)
	}
	if s.Data == nil || s.Data.Format == nil || s.Data.Format.Parse.Fields["mes"] != "date:'%Y-%m-%d'" {
		t.Fatalf("unexpected data format parse: %+v", s.Data)
	}
	if s.Encoding.X.TimeUnit == nil || s.Encoding.X.TimeUnit.FullName() != "yearmonth" {
		t.Fatalf("unexpected x timeUnit: %+v", s.Encoding.X.TimeUnit)
	}
	if s.Encoding.X.Axis == nil || !s.Encoding.X.Axis.Title.Null {
		t.Fatalf("expected x axis title null, got %+v", s.Encoding.X.Axis)
	}

	// Verify config cascade
	if s.Config.Background != "#FFFFFF" {
		t.Errorf("background = %q, want #FFFFFF", s.Config.Background)
	}
	if !s.Config.View.Stroke.Null {
		t.Errorf("expected view.stroke null, got %+v", s.Config.View.Stroke)
	}
	if s.Config.View.Step == nil || *s.Config.View.Step != 44 {
		t.Errorf("expected view.step 44, got %v", s.Config.View.Step)
	}
	axX := s.Config.ResolveAxis("x", "bottom", "band", s.Encoding.X.Axis)
	if axX.Grid == nil || *axX.Grid != false {
		t.Errorf("expected axisX.grid = false, got %v", axX.Grid)
	}
	if axX.LabelAngle == nil || *axX.LabelAngle != 0 {
		t.Errorf("expected axisX.labelAngle = 0, got %v", axX.LabelAngle)
	}
	if !axX.Title.Null {
		t.Errorf("expected axisX title null after resolve")
	}
	axY := s.Config.ResolveAxis("y", "left", "quantitative", s.Encoding.Y.Axis)
	if axY.Domain == nil || *axY.Domain != false {
		t.Errorf("expected axisY.domain = false, got %v", axY.Domain)
	}
	if axY.Ticks == nil || *axY.Ticks != false {
		t.Errorf("expected axisY.ticks = false, got %v", axY.Ticks)
	}
	if axY.Grid == nil || *axY.Grid != true {
		t.Errorf("expected axisY.grid = true, got %v", axY.Grid)
	}
	barMC := s.Config.ResolveMark("bar", nil, &s.Mark.MarkConfig)
	if barMC.Color != "#0072B2" || barMC.CornerRadiusEnd == nil || *barMC.CornerRadiusEnd != 3 {
		t.Errorf("unexpected bar mark config: %+v", barMC)
	}
}

func TestConfigPrecedenceSpecWinsOverTheme(t *testing.T) {
	t.Parallel()

	theme := map[string]any{
		"background": "#FFFFFF",
		"title":      map[string]any{"color": "#111111", "fontSize": 16},
	}
	specRaw := `{
  "title": "Spec wins",
  "config": {"background": "#ABCDEF", "title": {"color": "#222222"}},
  "data": {"values": [{"a": "X", "b": 1}]},
  "mark": "bar",
  "encoding": {"x": {"field": "a"}, "y": {"field": "b", "type": "quantitative"}}
}`
	s, err := Parse([]byte(specRaw), theme)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if s.Config.Background != "#ABCDEF" {
		t.Fatalf("background = %q, want #ABCDEF", s.Config.Background)
	}
	if s.Config.Title.Color != "#222222" {
		t.Fatalf("title.color = %q, want #222222", s.Config.Title.Color)
	}
	if s.Config.Title.FontSize == nil || *s.Config.Title.FontSize != 16 {
		t.Fatalf("title.fontSize should be preserved from theme as 16, got %v", s.Config.Title.FontSize)
	}
}

func TestValidationUnknownMarkAndDepthCap(t *testing.T) {
	t.Parallel()

	t.Run("unknown mark fails explicitly", func(t *testing.T) {
		t.Parallel()
		raw := `{"title": "Marca inexistente", "data": {"values": [{"x": 1}]}, "mark": "not_a_real_mark"}`
		_, err := Parse([]byte(raw))
		if err == nil || !strings.Contains(err.Error(), "not_a_real_mark") {
			t.Fatalf("expected error mentioning not_a_real_mark, got %v", err)
		}
	})

	t.Run("nesting depth cap 16 enforced", func(t *testing.T) {
		t.Parallel()
		// Build 18 nested layer specs (depth 0..17 > 16).
		var b strings.Builder
		for range 17 {
			b.WriteString(`{"layer":[`)
		}
		b.WriteString(`{"mark":"bar","data":{"values":[{"x":1}]}}`)
		for range 17 {
			b.WriteString(`]}`)
		}
		_, err := Parse([]byte(b.String()))
		if err == nil || !strings.Contains(err.Error(), "nesting depth") {
			t.Fatalf("expected nesting depth error, got %v", err)
		}
	})

	t.Run("valid depth 16 succeeds", func(t *testing.T) {
		t.Parallel()
		var b strings.Builder
		for range 16 {
			b.WriteString(`{"layer":[`)
		}
		b.WriteString(`{"mark":"bar","data":{"values":[{"x":1}]}}`)
		for range 16 {
			b.WriteString(`]}`)
		}
		if _, err := Parse([]byte(b.String())); err != nil {
			t.Fatalf("depth 16 should succeed, got %v", err)
		}
	})

	t.Run("unknown projection and field type fail", func(t *testing.T) {
		t.Parallel()
		_, err := Parse([]byte(`{"mark":"geoshape","projection":{"type":"flatEarth"}}`))
		if err == nil || !strings.Contains(err.Error(), "flatEarth") {
			t.Fatalf("expected projection error, got %v", err)
		}
		_, err = Parse([]byte(`{"mark":"bar","encoding":{"x":{"field":"a","type":"bogus"}}}`))
		if err == nil || !strings.Contains(err.Error(), "bogus") {
			t.Fatalf("expected field type error, got %v", err)
		}
	})
}

func TestPolymorphicFields(t *testing.T) {
	t.Parallel()

	raw := `{
  "title": ["Line 1", "Line 2"],
  "width": {"step": 40},
  "height": 250,
  "padding": {"top": 10, "right": 20, "bottom": 10, "left": 20},
  "autosize": {"type": "fit", "contains": "padding"},
  "data": {"values": [{"a": "X", "b": 10, "c": "S1"}]},
  "transform": [
    {"calculate": "datum.b * 2", "as": "b2"},
    {"fold": ["b", "b2"], "as": ["metric", "val"]},
    {"regression": "val", "on": "b", "method": "linear"}
  ],
  "mark": {"type": "line", "point": {"size": 64, "filled": true}, "strokeDash": [4, 2]},
  "encoding": {
    "x": {"field": "a", "type": "nominal", "sort": "-y", "axis": null},
    "y": {"field": "b", "type": "quantitative", "stack": null, "bin": {"maxbins": 10}},
    "color": {
      "field": "c",
      "type": "nominal",
      "legend": null,
      "condition": {"test": "datum.b > 5", "value": "#FF0000"}
    },
    "order": [{"field": "b", "type": "quantitative"}]
  }
}`
	s, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(s.Title.Text) != 2 || s.Title.Text[1] != "Line 2" {
		t.Fatalf("unexpected multiline title: %+v", s.Title)
	}
	if !s.Width.HasStep || s.Width.Step != 40 || s.Height.Value != 250 {
		t.Fatalf("unexpected width/height: %+v / %+v", s.Width, s.Height)
	}
	if !s.Mark.Point.Enabled || s.Mark.Point.Config == nil || *s.Mark.Point.Config.Size != 64 {
		t.Fatalf("unexpected mark.point overlay: %+v", s.Mark.Point)
	}
	if !s.Encoding.X.AxisNull || s.Encoding.X.Sort.Encoding != "y" || s.Encoding.X.Sort.Order != "descending" {
		t.Fatalf("unexpected x encoding: %+v", s.Encoding.X)
	}
	if !s.Encoding.Y.Stack.Disabled || !s.Encoding.Y.Bin.Enabled || s.Encoding.Y.Bin.MaxBins != 10 {
		t.Fatalf("unexpected y encoding: %+v", s.Encoding.Y)
	}
	if !s.Encoding.Color.LegendNull || len(s.Encoding.Color.Condition) != 1 {
		t.Fatalf("unexpected color encoding: %+v", s.Encoding.Color)
	}
	if len(s.Transform) != 3 || s.Transform[0].Kind() != "calculate" || s.Transform[1].Kind() != "fold" || s.Transform[2].Kind() != "regression" {
		t.Fatalf("unexpected transforms: %+v", s.Transform)
	}
}

func TestParseAllParityCorpusSpecs(t *testing.T) {
	t.Parallel()

	matches, err := filepath.Glob(filepath.Join("..", "..", "parity", "testdata", "*.vl.json"))
	if err != nil {
		t.Fatalf("glob parity specs: %v", err)
	}
	if len(matches) == 0 {
		t.Skip("parity corpus not present")
	}

	themeRaw, err := os.ReadFile(filepath.Join("..", "..", "parity", "testdata", "neutral_theme.json"))
	if err != nil {
		t.Fatalf("read neutral_theme.json: %v", err)
	}
	var theme map[string]any
	if err := json.Unmarshal(themeRaw, &theme); err != nil {
		t.Fatalf("unmarshal neutral_theme.json: %v", err)
	}

	for _, path := range matches {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if _, err := Parse(raw, theme); err != nil {
			t.Errorf("Parse(%s) failed: %v", filepath.Base(path), err)
		}
	}
}
