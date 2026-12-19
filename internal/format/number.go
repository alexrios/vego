package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// NumberSpec represents a parsed d3-format specifier:
// [[fill]align][sign][symbol][0][width][,][.precision][~][type]
type NumberSpec struct {
	Fill         rune
	Align        rune
	Sign         rune
	Symbol       rune
	Zero         bool
	Width        int
	Comma        bool
	Precision    int
	HasPrecision bool
	Trim         bool
	Type         rune
}

var siPrefixes = [17]string{
	"y", "z", "a", "f", "p", "n", "µ", "m",
	"",
	"k", "M", "G", "T", "P", "E", "Z", "Y",
}

// ParseNumberSpec parses a d3-format specifier string.
func ParseNumberSpec(spec string) (NumberSpec, error) {
	s := NumberSpec{
		Fill:  ' ',
		Align: '>',
		Sign:  '-',
	}
	if spec == "" {
		return s, nil
	}

	runes := []rune(spec)
	i := 0
	n := len(runes)

	isAlign := func(r rune) bool {
		return r == '<' || r == '>' || r == '=' || r == '^'
	}

	// [[fill]align]
	if i+1 < n && isAlign(runes[i+1]) {
		s.Fill = runes[i]
		s.Align = runes[i+1]
		i += 2
	} else if i < n && isAlign(runes[i]) {
		s.Align = runes[i]
		i++
	}

	// [sign]
	if i < n && (runes[i] == '+' || runes[i] == '-' || runes[i] == '(' || runes[i] == ' ') {
		s.Sign = runes[i]
		i++
	}

	// [symbol]
	if i < n && (runes[i] == '$' || runes[i] == '#') {
		s.Symbol = runes[i]
		i++
	}

	// [0]
	if i < n && runes[i] == '0' {
		s.Zero = true
		s.Fill = '0'
		s.Align = '='
		i++
	}

	// [width]
	if i < n && runes[i] >= '0' && runes[i] <= '9' {
		start := i
		for i < n && runes[i] >= '0' && runes[i] <= '9' {
			i++
		}
		w, err := strconv.Atoi(string(runes[start:i]))
		if err != nil {
			return NumberSpec{}, fmt.Errorf("invalid format width in %q: %w", spec, err)
		}
		s.Width = w
	}

	// [,]
	if i < n && runes[i] == ',' {
		s.Comma = true
		i++
	}

	// [.precision]
	if i < n && runes[i] == '.' {
		i++
		start := i
		for i < n && runes[i] >= '0' && runes[i] <= '9' {
			i++
		}
		if i == start {
			return NumberSpec{}, fmt.Errorf("missing precision digits in %q", spec)
		}
		p, err := strconv.Atoi(string(runes[start:i]))
		if err != nil {
			return NumberSpec{}, fmt.Errorf("invalid precision in %q: %w", spec, err)
		}
		s.Precision = p
		s.HasPrecision = true
	}

	// [~]
	if i < n && runes[i] == '~' {
		s.Trim = true
		i++
	}

	// [type]
	if i < n {
		t := runes[i]
		switch t {
		case 'e', 'f', 'g', 'r', 's', '%', 'p', 'd', 'b', 'o', 'x', 'X', 'c', 'n':
			s.Type = t
			i++
		case 'E':
			s.Type = 'e'
			i++
		case 'F':
			s.Type = 'f'
			i++
		case 'G':
			s.Type = 'g'
			i++
		case 'R':
			s.Type = 'r'
			i++
		case 'S':
			s.Type = 's'
			i++
		case 'P':
			s.Type = 'p'
			i++
		case 'D':
			s.Type = 'd'
			i++
		case 'N':
			s.Type = 'n'
			i++
		default:
			return NumberSpec{}, fmt.Errorf("unsupported format type %q in %q", t, spec)
		}
	}

	if i != n {
		return NumberSpec{}, fmt.Errorf("invalid format specifier %q at %q", spec, string(runes[i:]))
	}

	if s.Type == 'n' {
		s.Comma = true
		s.Type = 'g'
	}

	return s, nil
}

// FormatNumber parses spec and formats value using loc.
func FormatNumber(spec string, value float64, loc FormatLocale) (string, error) {
	parsed, err := ParseNumberSpec(spec)
	if err != nil {
		return "", err
	}
	return parsed.Format(value, loc), nil
}

// Format formats value according to the parsed specifier and locale.
func (s NumberSpec) Format(value float64, loc FormatLocale) string {
	return s.formatWithPrefix(value, loc, false, 0)
}

// FormatPrefix formats value using an SI prefix fixed by refValue (d3.formatPrefix).
func FormatPrefix(spec string, refValue, value float64, loc FormatLocale) (string, error) {
	parsed, err := ParseNumberSpec(spec)
	if err != nil {
		return "", err
	}
	pe := siPrefixExponent(refValue)
	return parsed.formatWithPrefix(value, loc, true, pe), nil
}

func (s NumberSpec) formatWithPrefix(value float64, loc FormatLocale, fixedPrefix bool, prefixExp int) string {
	loc = loc.normalized()

	if math.IsNaN(value) {
		return loc.NaN
	}
	if math.IsInf(value, 0) {
		return s.applyPadding(value < 0, "", "Infinity", "", loc)
	}

	if s.Type == 'c' {
		return s.applyPadding(false, "", string(rune(value)), "", loc)
	}

	negative := math.Signbit(value) && value != 0
	absVal := math.Abs(value)

	// Scale for percent types before formatting.
	if s.Type == '%' || s.Type == 'p' {
		absVal *= 100
	}

	// Determine effective precision and trim.
	prec := s.Precision
	trim := s.Trim
	typ := s.Type
	if !s.HasPrecision {
		switch typ {
		case 0:
			prec = 12
			trim = true
		case 'b', 'o', 'd', 'x', 'X':
			prec = 0
		default:
			prec = 6
		}
	}

	var body string
	var siSuffix string
	var basePrefix string
	allowGroup := s.Comma

	if fixedPrefix {
		scaled := absVal / math.Pow10(prefixExp)
		body = formatFixed(scaled, prec)
		siSuffix = siPrefixes[prefixExp/3+8]
	} else {
		switch typ {
		case 0:
			body = formatGeneral(absVal, prec)
		case 'f', '%':
			body = formatFixed(absVal, prec)
		case 'e':
			body = formatExponent(absVal, prec)
		case 'g':
			if prec < 1 {
				prec = 1
			}
			body = formatGeneral(absVal, prec)
		case 'r', 'p':
			if prec < 1 {
				prec = 1
			}
			body = formatRounded(absVal, prec)
		case 's':
			if prec < 1 {
				prec = 1
			}
			body, siSuffix = formatSI(absVal, prec)
		case 'd':
			rounded := math.Round(absVal)
			if rounded >= 1e21 {
				body = formatExponent(rounded, 0)
			} else {
				body = strconv.FormatFloat(rounded, 'f', 0, 64)
			}
		case 'b':
			allowGroup = false
			body = strconv.FormatInt(int64(math.Round(absVal)), 2)
			if s.Symbol == '#' {
				basePrefix = "0b"
			}
		case 'o':
			allowGroup = false
			body = strconv.FormatInt(int64(math.Round(absVal)), 8)
			if s.Symbol == '#' {
				basePrefix = "0o"
			}
		case 'x':
			allowGroup = false
			body = strconv.FormatInt(int64(math.Round(absVal)), 16)
			if s.Symbol == '#' {
				basePrefix = "0x"
			}
		case 'X':
			allowGroup = false
			body = strings.ToUpper(strconv.FormatInt(int64(math.Round(absVal)), 16))
			if s.Symbol == '#' {
				basePrefix = "0X"
			}
		}
	}

	if trim {
		body = trimTrailingZeros(body)
	}

	// If rounding yielded zero, drop negative sign (matches d3-format).
	if negative && isFormattedZero(body) {
		negative = false
	}

	// Split integer and remainder (decimal/exponent) for localization and grouping.
	intPart, rest := splitIntAndRest(body)
	if allowGroup && !s.Zero {
		intPart = groupDigits(intPart, loc.Grouping, loc.Thousands)
	}
	if strings.HasPrefix(rest, ".") {
		rest = loc.Decimal + rest[1:]
	}

	suffix := siSuffix
	if typ == '%' || typ == 'p' {
		suffix += loc.Percent
	}

	// Handle zero-padded grouped numbers (d3-format groups zero-padding too).
	if allowGroup && s.Zero && s.Width > 0 {
		prefixLen := s.prefixRuneLen(negative, basePrefix, loc)
		suffixLen := s.suffixRuneLen(negative, suffix, loc)
		restLen := utf8.RuneCountInString(rest)
		target := s.Width - prefixLen - suffixLen - restLen
		if target > 0 {
			intPart = groupDigitsZeroPadded(intPart, target, loc.Grouping, loc.Thousands)
		} else {
			intPart = groupDigits(intPart, loc.Grouping, loc.Thousands)
		}
		return s.applyPadding(negative, basePrefix, intPart+rest, suffix, loc)
	}

	return s.applyPadding(negative, basePrefix, intPart+rest, suffix, loc)
}

func (s NumberSpec) prefixAndSuffix(negative bool, basePrefix, suffix string, loc FormatLocale) (string, string) {
	var currPrefix, currSuffix string
	if s.Symbol == '$' {
		currPrefix = loc.Currency[0]
		currSuffix = loc.Currency[1]
	}

	var pre, post string
	if negative {
		if s.Sign == '(' {
			pre = "(" + currPrefix + basePrefix
			post = suffix + currSuffix + ")"
		} else {
			pre = loc.Minus + currPrefix + basePrefix
			post = suffix + currSuffix
		}
	} else {
		signStr := ""
		if s.Sign == '+' || s.Sign == ' ' {
			signStr = string(s.Sign)
		}
		pre = signStr + currPrefix + basePrefix
		post = suffix + currSuffix
	}
	return pre, post
}

func (s NumberSpec) prefixRuneLen(negative bool, basePrefix string, loc FormatLocale) int {
	pre, _ := s.prefixAndSuffix(negative, basePrefix, "", loc)
	return utf8.RuneCountInString(pre)
}

func (s NumberSpec) suffixRuneLen(negative bool, suffix string, loc FormatLocale) int {
	_, post := s.prefixAndSuffix(negative, "", suffix, loc)
	return utf8.RuneCountInString(post)
}

func (s NumberSpec) applyPadding(negative bool, basePrefix, body, suffix string, loc FormatLocale) string {
	pre, post := s.prefixAndSuffix(negative, basePrefix, suffix, loc)
	full := pre + body + post
	if s.Width <= 0 {
		return full
	}
	runeLen := utf8.RuneCountInString(full)
	if runeLen >= s.Width {
		return full
	}
	padCount := s.Width - runeLen
	pad := strings.Repeat(string(s.Fill), padCount)
	switch s.Align {
	case '<':
		return full + pad
	case '=':
		return pre + pad + body + post
	case '^':
		left := padCount / 2
		right := padCount - left
		return strings.Repeat(string(s.Fill), left) + full + strings.Repeat(string(s.Fill), right)
	default: // '>'
		return pad + full
	}
}

func formatFixed(v float64, prec int) string {
	return strconv.FormatFloat(v, 'f', prec, 64)
}

func formatExponent(v float64, prec int) string {
	raw := strconv.FormatFloat(v, 'e', prec, 64)
	return normalizeExponent(raw)
}

func formatGeneral(v float64, prec int) string {
	if v == 0 {
		if prec <= 1 {
			return "0"
		}
		return "0." + strings.Repeat("0", prec-1)
	}
	digits, exp := decimalParts(v, prec)
	// Match JS Number.prototype.toPrecision: use exponential notation when exp < -6 or exp >= prec.
	if exp < -6 || exp >= prec {
		var mantissa string
		if len(digits) == 1 {
			mantissa = digits
		} else {
			mantissa = digits[:1] + "." + digits[1:]
		}
		sign := "+"
		e := exp
		if e < 0 {
			sign = "-"
			e = -e
		}
		return mantissa + "e" + sign + strconv.Itoa(e)
	}
	if exp < 0 {
		return "0." + strings.Repeat("0", -exp-1) + digits
	}
	if exp+1 >= len(digits) {
		return digits
	}
	return digits[:exp+1] + "." + digits[exp+1:]
}

// formatRounded formats absVal rounded to p significant digits in decimal notation (d3-format 'r').
func formatRounded(v float64, p int) string {
	if v == 0 {
		if p <= 1 {
			return "0"
		}
		return "0." + strings.Repeat("0", p-1)
	}
	digits, exp := decimalParts(v, p)
	// v ≈ 0.digits * 10^(exp+1), or digits[0].digits[1:] * 10^exp
	if exp < 0 {
		return "0." + strings.Repeat("0", -exp-1) + digits
	}
	if exp+1 >= len(digits) {
		return digits + strings.Repeat("0", exp+1-len(digits))
	}
	return digits[:exp+1] + "." + digits[exp+1:]
}

// formatSI formats absVal with SI prefix and p significant digits.
func formatSI(v float64, p int) (string, string) {
	if v == 0 {
		if p <= 1 {
			return "0", ""
		}
		return "0." + strings.Repeat("0", p-1), ""
	}
	digits, exp := decimalParts(v, p)
	pe := clampSIPrefixExp(exp)
	shiftedExp := exp - pe

	var body string
	if shiftedExp < 0 {
		body = "0." + strings.Repeat("0", -shiftedExp-1) + digits
	} else if shiftedExp+1 >= len(digits) {
		body = digits + strings.Repeat("0", shiftedExp+1-len(digits))
	} else {
		body = digits[:shiftedExp+1] + "." + digits[shiftedExp+1:]
	}
	return body, siPrefixes[pe/3+8]
}

// decimalParts returns the p significant digits and base-10 exponent of positive v.
func decimalParts(v float64, p int) (string, int) {
	if p < 1 {
		p = 1
	}
	raw := strconv.FormatFloat(v, 'e', p-1, 64)
	eIdx := strings.IndexByte(raw, 'e')
	mantissa := raw[:eIdx]
	exp, _ := strconv.Atoi(raw[eIdx+1:])
	digits := strings.ReplaceAll(mantissa, ".", "")
	return digits, exp
}

func siPrefixExponent(v float64) int {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	_, exp := decimalParts(math.Abs(v), 1)
	return clampSIPrefixExp(exp)
}

func clampSIPrefixExp(exp int) int {
	// Floor division by 3.
	q := int(math.Floor(float64(exp) / 3.0))
	q = max(-8, min(8, q))
	return q * 3
}

// normalizeExponent formats Go's "1.23e+05" to JS/D3 style "1.23e+5" for single-digit exponents.
func normalizeExponent(s string) string {
	idx := strings.IndexByte(s, 'e')
	if idx < 0 {
		return s
	}
	mantissa := s[:idx]
	expPart := s[idx+1:]
	if len(expPart) >= 2 && (expPart[0] == '+' || expPart[0] == '-') {
		sign := expPart[:1]
		num := strings.TrimLeft(expPart[1:], "0")
		if num == "" {
			num = "0"
		}
		return mantissa + "e" + sign + num
	}
	return s
}

func trimTrailingZeros(s string) string {
	expPart := ""
	if idx := strings.IndexByte(s, 'e'); idx >= 0 {
		expPart = s[idx:]
		s = s[:idx]
	}
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s + expPart
}

func isFormattedZero(s string) bool {
	if idx := strings.IndexByte(s, 'e'); idx >= 0 {
		s = s[:idx]
	}
	for _, r := range s {
		if r >= '1' && r <= '9' {
			return false
		}
		if (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func splitIntAndRest(s string) (string, string) {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return s[:i], s[i:]
		}
	}
	return s, ""
}

func groupDigits(intPart string, grouping []int, sep string) string {
	if len(grouping) == 0 || sep == "" || len(intPart) == 0 {
		return intPart
	}
	var parts []string
	i := len(intPart)
	gIdx := 0
	for i > 0 {
		g := grouping[gIdx]
		if g <= 0 {
			parts = append(parts, intPart[:i])
			break
		}
		if gIdx+1 < len(grouping) {
			gIdx++
		}
		start := max(0, i-g)
		parts = append(parts, intPart[start:i])
		i = start
	}
	var b strings.Builder
	for j := len(parts) - 1; j >= 0; j-- {
		if j < len(parts)-1 {
			b.WriteString(sep)
		}
		b.WriteString(parts[j])
	}
	return b.String()
}

func groupDigitsZeroPadded(intPart string, targetWidth int, grouping []int, sep string) string {
	if len(grouping) == 0 || sep == "" {
		if len(intPart) < targetWidth {
			return strings.Repeat("0", targetWidth-len(intPart)) + intPart
		}
		return intPart
	}
	for {
		grouped := groupDigits(intPart, grouping, sep)
		if utf8.RuneCountInString(grouped) >= targetWidth {
			return grouped
		}
		intPart = "0" + intPart
	}
}

// PrecisionFixed returns a suggested decimal precision for fixed-point notation given a numeric step (d3.precisionFixed).
func PrecisionFixed(step float64) int {
	return max(0, -exponent(math.Abs(step)))
}

// PrecisionPrefix returns a suggested decimal precision for SI-prefix notation given step and reference value (d3.precisionPrefix).
func PrecisionPrefix(step, value float64) int {
	return max(0, siPrefixExponent(value)-exponent(math.Abs(step)))
}

// PrecisionRound returns a suggested significant-digit precision for rounded notation (d3.precisionRound).
func PrecisionRound(step, maxVal float64) int {
	step = math.Abs(step)
	maxVal = math.Abs(maxVal) - step
	return max(0, exponent(maxVal)-exponent(step)) + 1
}

func exponent(x float64) int {
	if x == 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	_, exp := decimalParts(x, 1)
	return exp
}
