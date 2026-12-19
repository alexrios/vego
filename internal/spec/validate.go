package spec

import (
	"fmt"
	"strings"
)

// IsValidMarkType reports whether t is a supported Vega-Lite v5 primitive or composite mark.
func IsValidMarkType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "area", "bar", "circle", "geoshape", "image", "line", "point",
		"rect", "rule", "square", "text", "tick", "trail", "arc",
		"boxplot", "errorbar", "errorband":
		return true
	default:
		return false
	}
}

// IsValidFieldType reports whether t is a valid Vega-Lite v5 field type.
func IsValidFieldType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "", "quantitative", "temporal", "ordinal", "nominal", "geojson":
		return true
	default:
		return false
	}
}

// IsValidScaleType reports whether t is a valid Vega-Lite v5 scale type.
func IsValidScaleType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "", "linear", "log", "pow", "sqrt", "symlog", "identity", "sequential",
		"time", "utc", "quantile", "quantize", "threshold", "bin-ordinal",
		"ordinal", "point", "band":
		return true
	default:
		return false
	}
}

// IsValidProjectionType reports whether t is one of the 17 core Vega projections.
func IsValidProjectionType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "", "albers", "albersusa", "azimuthalequalarea", "azimuthalequidistant",
		"conicconformal", "conicequalarea", "conicequidistant", "equalearth",
		"equirectangular", "gnomonic", "identity", "mercator", "mollweide",
		"naturalearth1", "orthographic", "stereographic", "transversemercator":
		return true
	default:
		return false
	}
}

// Validate checks a parsed Vega-Lite v5 Spec for structural, mark, encoding, scale,
// projection, and nesting-depth validity.
func Validate(s *Spec) error {
	if s == nil {
		return fmt.Errorf("vego: nil specification")
	}
	return validateNode(s, 0, false)
}

func validateNode(s *Spec, depth int, inheritedMark bool) error {
	if depth > MaxNestingDepth {
		return fmt.Errorf("vego: specification nesting depth exceeds maximum of %d", MaxNestingDepth)
	}
	if s == nil {
		return fmt.Errorf("vego: nil child specification at depth %d", depth)
	}

	if s.Autosize != nil && s.Autosize.Set && s.Autosize.Type != "" {
		switch s.Autosize.Type {
		case "pad", "fit", "fit-x", "fit-y", "none":
		default:
			return fmt.Errorf("vego: invalid autosize type %q", s.Autosize.Type)
		}
	}

	if s.Projection != nil && !IsValidProjectionType(s.Projection.Type) {
		return fmt.Errorf("vego: unknown projection type %q", s.Projection.Type)
	}

	if s.Width != nil && s.Width.Set {
		if s.Width.HasStep && s.Width.Step <= 0 {
			return fmt.Errorf("vego: width.step must be positive, got %v", s.Width.Step)
		}
		if !s.Width.HasStep && !s.Width.Container && s.Width.Value < 0 {
			return fmt.Errorf("vego: width must be non-negative, got %v", s.Width.Value)
		}
	}
	if s.Height != nil && s.Height.Set {
		if s.Height.HasStep && s.Height.Step <= 0 {
			return fmt.Errorf("vego: height.step must be positive, got %v", s.Height.Step)
		}
		if !s.Height.HasStep && !s.Height.Container && s.Height.Value < 0 {
			return fmt.Errorf("vego: height must be non-negative, got %v", s.Height.Value)
		}
	}

	hasMark := s.Mark != nil && s.Mark.Set
	hasLayer := len(s.Layer) > 0
	hasHConcat := len(s.HConcat) > 0
	hasVConcat := len(s.VConcat) > 0
	hasConcat := len(s.Concat) > 0
	hasSubSpec := s.Spec != nil

	if hasMark {
		if strings.TrimSpace(s.Mark.Type) == "" {
			return fmt.Errorf("vego: mark type cannot be empty")
		}
		if !IsValidMarkType(s.Mark.Type) {
			return fmt.Errorf("vego: unknown mark type %q", s.Mark.Type)
		}
	}

	if !hasMark && !hasLayer && !hasHConcat && !hasVConcat && !hasConcat && !hasSubSpec && !inheritedMark {
		return fmt.Errorf("vego: specification must define mark, layer, hconcat, vconcat, concat, or spec")
	}

	if err := validateEncoding(s.Encoding); err != nil {
		return err
	}

	if s.Facet != nil {
		if s.Spec == nil {
			return fmt.Errorf("vego: facet specification requires child spec")
		}
		if err := validateChannel("facet", s.Facet.Single); err != nil {
			return err
		}
		if err := validateChannel("facet.row", s.Facet.Row); err != nil {
			return err
		}
		if err := validateChannel("facet.column", s.Facet.Column); err != nil {
			return err
		}
	}

	if s.Repeat != nil && s.Spec == nil {
		return fmt.Errorf("vego: repeat specification requires child spec")
	}

	for i, child := range s.Layer {
		if err := validateNode(child, depth+1, hasMark || inheritedMark); err != nil {
			return fmt.Errorf("layer[%d]: %w", i, err)
		}
	}
	for i, child := range s.HConcat {
		if err := validateNode(child, depth+1, false); err != nil {
			return fmt.Errorf("hconcat[%d]: %w", i, err)
		}
	}
	for i, child := range s.VConcat {
		if err := validateNode(child, depth+1, false); err != nil {
			return fmt.Errorf("vconcat[%d]: %w", i, err)
		}
	}
	for i, child := range s.Concat {
		if err := validateNode(child, depth+1, false); err != nil {
			return fmt.Errorf("concat[%d]: %w", i, err)
		}
	}
	if s.Spec != nil {
		if err := validateNode(s.Spec, depth+1, false); err != nil {
			return fmt.Errorf("spec: %w", err)
		}
	}
	return nil
}

func validateEncoding(enc *Encoding) error {
	if enc == nil {
		return nil
	}
	channels := []struct {
		name string
		ch   *ChannelDef
	}{
		{"x", enc.X}, {"y", enc.Y}, {"x2", enc.X2}, {"y2", enc.Y2},
		{"xError", enc.XError}, {"yError", enc.YError}, {"xError2", enc.XError2}, {"yError2", enc.YError2},
		{"xOffset", enc.XOffset}, {"yOffset", enc.YOffset},
		{"theta", enc.Theta}, {"theta2", enc.Theta2}, {"radius", enc.Radius}, {"radius2", enc.Radius2},
		{"longitude", enc.Longitude}, {"latitude", enc.Latitude},
		{"longitude2", enc.Longitude2}, {"latitude2", enc.Latitude2},
		{"color", enc.Color}, {"fill", enc.Fill}, {"stroke", enc.Stroke},
		{"opacity", enc.Opacity}, {"fillOpacity", enc.FillOpacity}, {"strokeOpacity", enc.StrokeOpacity},
		{"strokeWidth", enc.StrokeWidth}, {"strokeDash", enc.StrokeDash},
		{"size", enc.Size}, {"shape", enc.Shape}, {"angle", enc.Angle},
		{"text", enc.Text}, {"key", enc.Key}, {"url", enc.URL},
		{"row", enc.Row}, {"column", enc.Column}, {"facet", enc.Facet},
	}
	for _, item := range channels {
		if err := validateChannel(item.name, item.ch); err != nil {
			return err
		}
	}
	for i, ch := range enc.Detail {
		if err := validateChannel(fmt.Sprintf("detail[%d]", i), ch); err != nil {
			return err
		}
	}
	for i, ch := range enc.Order {
		if err := validateChannel(fmt.Sprintf("order[%d]", i), ch); err != nil {
			return err
		}
	}
	return nil
}

func validateChannel(name string, ch *ChannelDef) error {
	if ch == nil {
		return nil
	}
	if !IsValidFieldType(ch.Type) {
		return fmt.Errorf("vego: encoding.%s: unknown field type %q", name, ch.Type)
	}
	if ch.Scale != nil && !IsValidScaleType(ch.Scale.Type) {
		return fmt.Errorf("vego: encoding.%s.scale: unknown scale type %q", name, ch.Scale.Type)
	}
	if ch.Stack != nil && ch.Stack.Set && !ch.Stack.Disabled {
		switch ch.Stack.Mode {
		case "zero", "normalize", "center":
		default:
			return fmt.Errorf("vego: encoding.%s.stack: invalid stack mode %q", name, ch.Stack.Mode)
		}
	}
	return nil
}
