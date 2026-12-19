package render

import (
	stdcolor "image/color"
	"math"
	"strconv"
	"strings"
)

// parseCSSColor parses hex (#RGB, #RGBA, #RRGGBB, #RRGGBBAA), rgb(), rgba(),
// hsl(), hsla(), CSS named colors, "transparent", and "none".
// Returns (col, true) when a visible color is parsed, or (zero, false) for
// empty/"none"/"transparent"/unrecognized values.
func parseCSSColor(raw string) (stdcolor.NRGBA, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" || s == "none" || s == "transparent" {
		return stdcolor.NRGBA{}, false
	}

	if strings.HasPrefix(s, "#") {
		return parseHexColor(s[1:])
	}
	if strings.HasPrefix(s, "rgb(") || strings.HasPrefix(s, "rgba(") {
		return parseRGBFunc(s)
	}
	if strings.HasPrefix(s, "hsl(") || strings.HasPrefix(s, "hsla(") {
		return parseHSLFunc(s)
	}
	if c, ok := namedCSSColors[s]; ok {
		return c, true
	}
	return stdcolor.NRGBA{}, false
}

func parseHexColor(hex string) (stdcolor.NRGBA, bool) {
	switch len(hex) {
	case 3:
		r, ok1 := parseHexNibble(hex[0])
		g, ok2 := parseHexNibble(hex[1])
		b, ok3 := parseHexNibble(hex[2])
		if !ok1 || !ok2 || !ok3 {
			return stdcolor.NRGBA{}, false
		}
		return stdcolor.NRGBA{R: r * 17, G: g * 17, B: b * 17, A: 255}, true
	case 4:
		r, ok1 := parseHexNibble(hex[0])
		g, ok2 := parseHexNibble(hex[1])
		b, ok3 := parseHexNibble(hex[2])
		a, ok4 := parseHexNibble(hex[3])
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return stdcolor.NRGBA{}, false
		}
		return stdcolor.NRGBA{R: r * 17, G: g * 17, B: b * 17, A: a * 17}, true
	case 6:
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return stdcolor.NRGBA{}, false
		}
		return stdcolor.NRGBA{
			R: uint8(v >> 16),
			G: uint8(v >> 8),
			B: uint8(v),
			A: 255,
		}, true
	case 8:
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return stdcolor.NRGBA{}, false
		}
		return stdcolor.NRGBA{
			R: uint8(v >> 24),
			G: uint8(v >> 16),
			B: uint8(v >> 8),
			A: uint8(v),
		}, true
	default:
		return stdcolor.NRGBA{}, false
	}
}

func parseHexNibble(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	default:
		return 0, false
	}
}

func parseRGBFunc(s string) (stdcolor.NRGBA, bool) {
	open := strings.IndexByte(s, '(')
	closeIdx := strings.LastIndexByte(s, ')')
	if open < 0 || closeIdx <= open {
		return stdcolor.NRGBA{}, false
	}
	inner := strings.ReplaceAll(s[open+1:closeIdx], "/", ",")
	parts := splitFuncArgs(inner)
	if len(parts) < 3 || len(parts) > 4 {
		return stdcolor.NRGBA{}, false
	}
	r, ok1 := parseChannel255(parts[0])
	g, ok2 := parseChannel255(parts[1])
	b, ok3 := parseChannel255(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return stdcolor.NRGBA{}, false
	}
	a := uint8(255)
	if len(parts) == 4 {
		af, ok4 := parseAlpha(parts[3])
		if !ok4 {
			return stdcolor.NRGBA{}, false
		}
		a = uint8(math.Round(clamp01(af) * 255))
	}
	return stdcolor.NRGBA{R: r, G: g, B: b, A: a}, true
}

func parseHSLFunc(s string) (stdcolor.NRGBA, bool) {
	open := strings.IndexByte(s, '(')
	closeIdx := strings.LastIndexByte(s, ')')
	if open < 0 || closeIdx <= open {
		return stdcolor.NRGBA{}, false
	}
	inner := strings.ReplaceAll(s[open+1:closeIdx], "/", ",")
	parts := splitFuncArgs(inner)
	if len(parts) < 3 || len(parts) > 4 {
		return stdcolor.NRGBA{}, false
	}
	hStr := strings.TrimSuffix(parts[0], "deg")
	h, err1 := strconv.ParseFloat(hStr, 64)
	sat, ok2 := parsePercent01(parts[1])
	lig, ok3 := parsePercent01(parts[2])
	if err1 != nil || !ok2 || !ok3 {
		return stdcolor.NRGBA{}, false
	}
	a := 1.0
	if len(parts) == 4 {
		af, ok4 := parseAlpha(parts[3])
		if !ok4 {
			return stdcolor.NRGBA{}, false
		}
		a = clamp01(af)
	}
	r, g, b := hslToRGB(h, sat, lig)
	return stdcolor.NRGBA{
		R: uint8(math.Round(r * 255)),
		G: uint8(math.Round(g * 255)),
		B: uint8(math.Round(b * 255)),
		A: uint8(math.Round(a * 255)),
	}, true
}

func splitFuncArgs(inner string) []string {
	if strings.ContainsRune(inner, ',') {
		raw := strings.Split(inner, ",")
		out := make([]string, 0, len(raw))
		for _, p := range raw {
			if t := strings.TrimSpace(p); t != "" {
				out = append(out, t)
			}
		}
		return out
	}
	return strings.Fields(inner)
}

func parseChannel255(s string) (uint8, bool) {
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, false
		}
		return uint8(math.Round(clamp01(v/100.0) * 255)), true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	if v < 0 {
		v = 0
	} else if v > 255 {
		v = 255
	}
	return uint8(math.Round(v)), true
}

func parsePercent01(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil {
		return 0, false
	}
	if strings.HasSuffix(s, "%") {
		v /= 100.0
	}
	return clamp01(v), true
}

func parseAlpha(s string) (float64, bool) {
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, false
		}
		return clamp01(v / 100.0), true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return clamp01(v), true
}

func hslToRGB(h, s, l float64) (r, g, b float64) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60.0, 2)-1))
	m := l - c/2
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return clamp01(r + m), clamp01(g + m), clamp01(b + m)
}

func applyOpacity(c stdcolor.NRGBA, op float64) stdcolor.NRGBA {
	op = clamp01(op)
	c.A = uint8(math.Round(float64(c.A) * op))
	return c
}

func toPremulRGBA(c stdcolor.NRGBA) stdcolor.RGBA {
	return stdcolor.RGBAModel.Convert(c).(stdcolor.RGBA)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// namedCSSColors is an immutable lookup table of standard CSS Color Module Level 4 named colors.
var namedCSSColors = map[string]stdcolor.NRGBA{
	"aliceblue":            {240, 248, 255, 255},
	"antiquewhite":         {250, 235, 215, 255},
	"aqua":                 {0, 255, 255, 255},
	"aquamarine":           {127, 255, 212, 255},
	"azure":                {240, 255, 255, 255},
	"beige":                {245, 245, 220, 255},
	"bisque":               {255, 228, 196, 255},
	"black":                {0, 0, 0, 255},
	"blanchedalmond":       {255, 235, 205, 255},
	"blue":                 {0, 0, 255, 255},
	"blueviolet":           {138, 43, 226, 255},
	"brown":                {165, 42, 42, 255},
	"burlywood":            {222, 184, 135, 255},
	"cadetblue":            {95, 158, 160, 255},
	"chartreuse":           {127, 255, 0, 255},
	"chocolate":            {210, 105, 30, 255},
	"coral":                {255, 127, 80, 255},
	"cornflowerblue":       {100, 149, 237, 255},
	"cornsilk":             {255, 248, 220, 255},
	"crimson":              {220, 20, 60, 255},
	"cyan":                 {0, 255, 255, 255},
	"darkblue":             {0, 0, 139, 255},
	"darkcyan":             {0, 139, 139, 255},
	"darkgoldenrod":        {184, 134, 11, 255},
	"darkgray":             {169, 169, 169, 255},
	"darkgreen":            {0, 100, 0, 255},
	"darkgrey":             {169, 169, 169, 255},
	"darkkhaki":            {189, 183, 107, 255},
	"darkmagenta":          {139, 0, 139, 255},
	"darkolivegreen":       {85, 107, 47, 255},
	"darkorange":           {255, 140, 0, 255},
	"darkorchid":           {153, 50, 204, 255},
	"darkred":              {139, 0, 0, 255},
	"darksalmon":           {233, 150, 122, 255},
	"darkseagreen":         {143, 188, 143, 255},
	"darkslateblue":        {72, 61, 139, 255},
	"darkslategray":        {47, 79, 79, 255},
	"darkslategrey":        {47, 79, 79, 255},
	"darkturquoise":        {0, 206, 209, 255},
	"darkviolet":           {148, 0, 211, 255},
	"deeppink":             {255, 20, 147, 255},
	"deepskyblue":          {0, 191, 255, 255},
	"dimgray":              {105, 105, 105, 255},
	"dimgrey":              {105, 105, 105, 255},
	"dodgerblue":           {30, 144, 255, 255},
	"firebrick":            {178, 34, 34, 255},
	"floralwhite":          {255, 250, 240, 255},
	"forestgreen":          {34, 139, 34, 255},
	"fuchsia":              {255, 0, 255, 255},
	"gainsboro":            {220, 220, 220, 255},
	"ghostwhite":           {248, 248, 255, 255},
	"gold":                 {255, 215, 0, 255},
	"goldenrod":            {218, 165, 32, 255},
	"gray":                 {128, 128, 128, 255},
	"green":                {0, 128, 0, 255},
	"greenyellow":          {173, 255, 47, 255},
	"grey":                 {128, 128, 128, 255},
	"honeydew":             {240, 255, 240, 255},
	"hotpink":              {255, 105, 180, 255},
	"indianred":            {205, 92, 92, 255},
	"indigo":               {75, 0, 130, 255},
	"ivory":                {255, 255, 240, 255},
	"khaki":                {240, 230, 140, 255},
	"lavender":             {230, 230, 250, 255},
	"lavenderblush":        {255, 240, 245, 255},
	"lawngreen":            {124, 252, 0, 255},
	"lemonchiffon":         {255, 250, 205, 255},
	"lightblue":            {173, 216, 230, 255},
	"lightcoral":           {240, 128, 128, 255},
	"lightcyan":            {224, 255, 255, 255},
	"lightgoldenrodyellow": {250, 250, 210, 255},
	"lightgray":            {211, 211, 211, 255},
	"lightgreen":           {144, 238, 144, 255},
	"lightgrey":            {211, 211, 211, 255},
	"lightpink":            {255, 182, 193, 255},
	"lightsalmon":          {255, 160, 122, 255},
	"lightseagreen":        {32, 178, 170, 255},
	"lightskyblue":         {135, 206, 250, 255},
	"lightslategray":       {119, 136, 153, 255},
	"lightslategrey":       {119, 136, 153, 255},
	"lightsteelblue":       {176, 196, 222, 255},
	"lightyellow":          {255, 255, 224, 255},
	"lime":                 {0, 255, 0, 255},
	"limegreen":            {50, 205, 50, 255},
	"linen":                {250, 240, 230, 255},
	"magenta":              {255, 0, 255, 255},
	"maroon":               {128, 0, 0, 255},
	"mediumaquamarine":     {102, 205, 170, 255},
	"mediumblue":           {0, 0, 205, 255},
	"mediumorchid":         {186, 85, 211, 255},
	"mediumpurple":         {147, 112, 219, 255},
	"mediumseagreen":       {60, 179, 113, 255},
	"mediumslateblue":      {123, 104, 238, 255},
	"mediumspringgreen":    {0, 250, 154, 255},
	"mediumturquoise":      {72, 209, 204, 255},
	"mediumvioletred":      {199, 21, 133, 255},
	"midnightblue":         {25, 25, 112, 255},
	"mintcream":            {245, 255, 250, 255},
	"mistyrose":            {255, 228, 225, 255},
	"moccasin":             {255, 228, 181, 255},
	"navajowhite":          {255, 222, 173, 255},
	"navy":                 {0, 0, 128, 255},
	"oldlace":              {253, 245, 230, 255},
	"olive":                {128, 128, 0, 255},
	"olivedrab":            {107, 142, 35, 255},
	"orange":               {255, 165, 0, 255},
	"orangered":            {255, 69, 0, 255},
	"orchid":               {218, 112, 214, 255},
	"palegoldenrod":        {238, 232, 170, 255},
	"palegreen":            {152, 251, 152, 255},
	"paleturquoise":        {175, 238, 238, 255},
	"palevioletred":        {219, 112, 147, 255},
	"papayawhip":           {255, 239, 213, 255},
	"peachpuff":            {255, 218, 185, 255},
	"peru":                 {205, 133, 63, 255},
	"pink":                 {255, 192, 203, 255},
	"plum":                 {221, 160, 221, 255},
	"powderblue":           {176, 224, 230, 255},
	"purple":               {128, 0, 128, 255},
	"rebeccapurple":        {102, 51, 153, 255},
	"red":                  {255, 0, 0, 255},
	"rosybrown":            {188, 143, 143, 255},
	"royalblue":            {65, 105, 225, 255},
	"saddlebrown":          {139, 69, 19, 255},
	"salmon":               {250, 128, 114, 255},
	"sandybrown":           {244, 164, 96, 255},
	"seagreen":             {46, 139, 87, 255},
	"seashell":             {255, 245, 238, 255},
	"sienna":               {160, 82, 45, 255},
	"silver":               {192, 192, 192, 255},
	"skyblue":              {135, 206, 235, 255},
	"slateblue":            {106, 90, 205, 255},
	"slategray":            {112, 128, 144, 255},
	"slategrey":            {112, 128, 144, 255},
	"snow":                 {255, 250, 250, 255},
	"springgreen":          {0, 255, 127, 255},
	"steelblue":            {70, 130, 180, 255},
	"tan":                  {210, 180, 140, 255},
	"teal":                 {0, 128, 128, 255},
	"thistle":              {216, 191, 216, 255},
	"tomato":               {255, 99, 71, 255},
	"turquoise":            {64, 224, 208, 255},
	"violet":               {238, 130, 238, 255},
	"wheat":                {245, 222, 179, 255},
	"white":                {255, 255, 255, 255},
	"whitesmoke":           {245, 245, 245, 255},
	"yellow":               {255, 255, 0, 255},
	"yellowgreen":          {154, 205, 50, 255},
}
