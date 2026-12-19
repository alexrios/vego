// Package spec parses, validates, and resolves Vega-Lite v5 specifications and theme configs.
package spec

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"
)

// NullableString distinguishes omitted, explicit JSON null, and a string value.
// It also accepts string arrays (joined by newline) for multi-line titles.
type NullableString struct {
	Set   bool
	Null  bool
	Value string
	Lines []string
}

func (n *NullableString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	n.Set = true
	if bytes.Equal(trimmed, []byte("null")) {
		n.Null = true
		n.Value = ""
		n.Lines = nil
		return nil
	}
	n.Null = false
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var lines []string
		if err := json.Unmarshal(trimmed, &lines); err != nil {
			return fmt.Errorf("expected string or []string: %w", err)
		}
		n.Lines = lines
		n.Value = strings.Join(lines, "\n")
		return nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return fmt.Errorf("expected string or null: %w", err)
	}
	n.Value = s
	if s != "" {
		n.Lines = strings.Split(s, "\n")
	} else {
		n.Lines = nil
	}
	return nil
}

// NullableFloat distinguishes omitted, explicit JSON null, and a float64 value.
type NullableFloat struct {
	Set   bool
	Null  bool
	Value float64
}

func (n *NullableFloat) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	n.Set = true
	if bytes.Equal(trimmed, []byte("null")) {
		n.Null = true
		n.Value = 0
		return nil
	}
	n.Null = false
	var f float64
	if err := json.Unmarshal(trimmed, &f); err != nil {
		return fmt.Errorf("expected number or null: %w", err)
	}
	n.Value = f
	return nil
}

// NullableBool distinguishes omitted, explicit JSON null, and a bool value.
type NullableBool struct {
	Set   bool
	Null  bool
	Value bool
}

func (n *NullableBool) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	n.Set = true
	if bytes.Equal(trimmed, []byte("null")) {
		n.Null = true
		n.Value = false
		return nil
	}
	n.Null = false
	var b bool
	if err := json.Unmarshal(trimmed, &b); err != nil {
		return fmt.Errorf("expected boolean or null: %w", err)
	}
	n.Value = b
	return nil
}

// StringOrStrings unmarshals either a single JSON string or a JSON array of strings.
type StringOrStrings []string

func (s *StringOrStrings) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*s = nil
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var arr []string
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return fmt.Errorf("expected []string: %w", err)
		}
		*s = arr
		return nil
	}
	var single string
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return fmt.Errorf("expected string or []string: %w", err)
	}
	*s = []string{single}
	return nil
}

// FloatOrBool unmarshals either a boolean or a number (e.g. labelFlush).
type FloatOrBool struct {
	Set    bool
	IsBool bool
	Bool   bool
	Float  float64
}

func (fb *FloatOrBool) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		fb.Set = false
		return nil
	}
	fb.Set = true
	if bytes.Equal(trimmed, []byte("true")) {
		fb.IsBool = true
		fb.Bool = true
		return nil
	}
	if bytes.Equal(trimmed, []byte("false")) {
		fb.IsBool = true
		fb.Bool = false
		return nil
	}
	var f float64
	if err := json.Unmarshal(trimmed, &f); err != nil {
		return fmt.Errorf("expected boolean or number: %w", err)
	}
	fb.IsBool = false
	fb.Float = f
	return nil
}

// LabelOverlap unmarshals Vega-Lite labelOverlap: bool ("parity" when true, "" when false) or string ("parity" / "greedy").
type LabelOverlap struct {
	Set  bool
	Mode string // "", "parity", "greedy"
}

func (lo *LabelOverlap) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		lo.Set = true
		lo.Mode = ""
		return nil
	}
	lo.Set = true
	if bytes.Equal(trimmed, []byte("true")) {
		lo.Mode = "parity"
		return nil
	}
	if bytes.Equal(trimmed, []byte("false")) {
		lo.Mode = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return fmt.Errorf("expected boolean or string for labelOverlap: %w", err)
	}
	lo.Mode = strings.ToLower(strings.TrimSpace(s))
	return nil
}

// FontWeight unmarshals numeric (100..900) or CSS keyword ("normal", "bold", "medium", "semibold", etc.) weights.
type FontWeight struct {
	Set   bool
	Value int
}

func (fw *FontWeight) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		fw.Set = false
		fw.Value = 0
		return nil
	}
	fw.Set = true
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid fontWeight string: %w", err)
		}
		fw.Value = parseFontWeightString(s)
		return nil
	}
	var f float64
	if err := json.Unmarshal(trimmed, &f); err != nil {
		return fmt.Errorf("expected number or string for fontWeight: %w", err)
	}
	fw.Value = int(f)
	return nil
}

func parseFontWeightString(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "thin":
		return 100
	case "extralight", "ultralight":
		return 200
	case "light", "lighter":
		return 300
	case "normal", "regular", "":
		return 400
	case "medium":
		return 500
	case "semibold", "demibold":
		return 600
	case "bold", "bolder":
		return 700
	case "extrabold", "ultrabold":
		return 800
	case "black", "heavy":
		return 900
	default:
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n > 0 {
			return n
		}
		return 400
	}
}

// Padding represents scalar or 4-sided chart padding.
type Padding struct {
	Set    bool
	Top    float64
	Right  float64
	Bottom float64
	Left   float64
}

func (p *Padding) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		p.Set = false
		return nil
	}
	p.Set = true
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var obj struct {
			Top    float64 `json:"top"`
			Right  float64 `json:"right"`
			Bottom float64 `json:"bottom"`
			Left   float64 `json:"left"`
		}
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return fmt.Errorf("invalid padding object: %w", err)
		}
		p.Top, p.Right, p.Bottom, p.Left = obj.Top, obj.Right, obj.Bottom, obj.Left
		return nil
	}
	var v float64
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return fmt.Errorf("expected number or object for padding: %w", err)
	}
	p.Top, p.Right, p.Bottom, p.Left = v, v, v, v
	return nil
}

// SizeSpec represents Vega-Lite width or height: number, "container", or {"step": N}.
type SizeSpec struct {
	Set       bool
	Value     float64
	Step      float64
	HasStep   bool
	Container bool
}

func (sz *SizeSpec) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		sz.Set = false
		return nil
	}
	sz.Set = true
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid size string: %w", err)
		}
		if strings.EqualFold(s, "container") {
			sz.Container = true
			return nil
		}
		return fmt.Errorf("unsupported size string %q", s)
	}
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var obj struct {
			Step float64 `json:"step"`
		}
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return fmt.Errorf("invalid step size object: %w", err)
		}
		sz.HasStep = true
		sz.Step = obj.Step
		return nil
	}
	var v float64
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return fmt.Errorf("expected number, \"container\", or {\"step\": N}: %w", err)
	}
	sz.Value = v
	return nil
}

// Autosize represents Vega-Lite autosize string or object.
type Autosize struct {
	Set      bool
	Type     string // "pad", "fit", "fit-x", "fit-y", "none"
	Contains string // "content", "padding"
	Resize   bool
}

func (a *Autosize) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		a.Set = false
		return nil
	}
	a.Set = true
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid autosize string: %w", err)
		}
		a.Type = s
		return nil
	}
	var obj struct {
		Type     string `json:"type"`
		Contains string `json:"contains"`
		Resize   bool   `json:"resize"`
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return fmt.Errorf("invalid autosize object: %w", err)
	}
	a.Type = obj.Type
	a.Contains = obj.Contains
	a.Resize = obj.Resize
	return nil
}

// AnyValue wraps jsontext.Value with a Set flag so omitted vs explicit null is preserved.
type AnyValue struct {
	Set bool
	Raw jsontext.Value
}

func (a *AnyValue) UnmarshalJSON(data []byte) error {
	a.Set = true
	a.Raw = append(jsontext.Value(nil), data...)
	return nil
}

// IsNull reports whether the raw JSON value is literally null.
func (a AnyValue) IsNull() bool {
	return a.Set && bytes.Equal(bytes.TrimSpace(a.Raw), []byte("null"))
}

// Decode unmarshals the raw value into a generic Go value.
func (a AnyValue) Decode() (any, error) {
	if !a.Set {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal(a.Raw, &v); err != nil {
		return nil, err
	}
	return v, nil
}

// TickCount represents Vega-Lite axis.tickCount: a numeric count, a time interval
// string ("second", "minute", "hour", "day", "week", "month", "year"), or an
// interval object ({"interval": "month", "step": 2}).
type TickCount struct {
	Set      bool
	Count    float64
	Interval string
	Step     int
}

func normalizeTickInterval(s string) (string, bool) {
	norm := strings.ToLower(strings.TrimSpace(s))
	switch norm {
	case "second", "minute", "hour", "day", "week", "month", "year":
		return norm, true
	default:
		return "", false
	}
}

func (tc *TickCount) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*tc = TickCount{}
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid tickCount string: %w", err)
		}
		iv, ok := normalizeTickInterval(s)
		if !ok {
			return fmt.Errorf("unsupported tickCount interval %q", s)
		}
		*tc = TickCount{Set: true, Interval: iv, Step: 1}
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var obj struct {
			Interval string  `json:"interval"`
			Step     float64 `json:"step"`
		}
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return fmt.Errorf("invalid tickCount object: %w", err)
		}
		iv, ok := normalizeTickInterval(obj.Interval)
		if !ok {
			return fmt.Errorf("unsupported tickCount interval %q", obj.Interval)
		}
		step := int(obj.Step)
		if step <= 0 {
			step = 1
		}
		*tc = TickCount{Set: true, Interval: iv, Step: step}
		return nil
	}
	var f float64
	if err := json.Unmarshal(trimmed, &f); err != nil {
		return fmt.Errorf("expected number, interval string, or {interval, step} object for tickCount: %w", err)
	}
	*tc = TickCount{Set: true, Count: f}
	return nil
}

func (tc TickCount) MarshalJSON() ([]byte, error) {
	if !tc.Set {
		return []byte("null"), nil
	}
	if tc.Interval != "" {
		if tc.Step > 1 {
			return json.Marshal(struct {
				Interval string `json:"interval"`
				Step     int    `json:"step"`
			}{
				Interval: tc.Interval,
				Step:     tc.Step,
			})
		}
		return json.Marshal(tc.Interval)
	}
	return json.Marshal(tc.Count)
}
