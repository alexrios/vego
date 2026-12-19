package format

import (
	"math"
	"testing"
	"time"
)

func TestFormatNumberPtBRAndEnUS(t *testing.T) {
	t.Parallel()

	ptBR := PtBRFormat()
	enUS := EnUSFormat()

	cases := []struct {
		name string
		spec string
		val  float64
		loc  FormatLocale
		want string
	}{
		{"pt-BR thousands int", ",.0f", 10000, ptBR, "10.000"},
		{"pt-BR decimal", ",.1f", 12.5, ptBR, "12,5"},
		{"pt-BR currency", "$,.2f", 1250, ptBR, "R$ 1.250,00"},
		{"pt-BR negative currency", "$,.2f", -1250.5, ptBR, "-R$ 1.250,50"},
		{"pt-BR paren currency", "($,.2f", -1250.5, ptBR, "(R$ 1.250,50)"},
		{"pt-BR comma default", ",", 10000, ptBR, "10.000"},
		{"pt-BR comma float", ",", 12345.67, ptBR, "12.345,67"},
		{"pt-BR percent", ".1%", 0.125, ptBR, "12,5%"},
		{"pt-BR percent rounded", ".2p", 0.1256, ptBR, "13%"},
		{"en-US currency", "$,.2f", 1250, enUS, "$1,250.00"},
		{"en-US SI k", ".2s", 1500, enUS, "1.5k"},
		{"en-US SI spillover", ".2s", 999.9, enUS, "1.0k"},
		{"en-US SI M", ".3s", 2500000, enUS, "2.50M"},
		{"en-US SI trim", "~s", 1500, enUS, "1.5k"},
		{"en-US SI small", ".2s", 0.0042, enUS, "4.2m"},
		{"en-US SI micro", ".2s", 0.0000042, enUS, "4.2µ"},
		{"en-US exponent", ".2e", 1234, enUS, "1.23e+3"},
		{"en-US general", ".3g", 12.34, enUS, "12.3"},
		{"en-US rounded", ".3r", 12345, enUS, "12300"},
		{"en-US integer d", ",d", 10000, enUS, "10,000"},
		{"en-US plus sign", "+.1f", 3.2, enUS, "+3.2"},
		{"en-US space sign", " .1f", 3.2, enUS, " 3.2"},
		{"en-US zero pad", "06.1f", 3.2, enUS, "0003.2"},
		{"en-US zero pad neg", "06.1f", -3.2, enUS, "-003.2"},
		{"en-US align left", "*<8.1f", 3.2, enUS, "3.2*****"},
		{"en-US align center", "*^7.1f", 3.2, enUS, "**3.2**"},
		{"en-US align after sign", "*=7.1f", -3.2, enUS, "-***3.2"},
		{"en-US trim zeros", ".3~f", 12.5, enUS, "12.5"},
		{"en-US trim all", ".3~f", 12.0, enUS, "12"},
		{"en-US neg zero rounds", ".1f", -0.0001, enUS, "0.0"},
		{"en-US hex", "#x", 255, enUS, "0xff"},
		{"en-US HEX", "#X", 255, enUS, "0XFF"},
		{"en-US bin", "#b", 10, enUS, "0b1010"},
		{"en-US oct", "#o", 10, enUS, "0o12"},
		{"en-US NaN", ".2f", math.NaN(), enUS, "NaN"},
		{"en-US Inf", ".2f", math.Inf(1), enUS, "Infinity"},
		{"en-US -Inf", ".2f", math.Inf(-1), enUS, "-Infinity"},
		{"en-US empty spec", "", 12.5, enUS, "12.5"},
		{"en-US shorthand n", ".4n", 1234.6, enUS, "1,235"},
		{"en-US general trailing zeros", ".4g", 12, enUS, "12.00"},
		{"en-US general trimmed", ".4~g", 12, enUS, "12"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := FormatNumber(tc.spec, tc.val, tc.loc)
			if err != nil {
				t.Fatalf("FormatNumber(%q, %v) error: %v", tc.spec, tc.val, err)
			}
			if got != tc.want {
				t.Errorf("FormatNumber(%q, %v) = %q, want %q", tc.spec, tc.val, got, tc.want)
			}
		})
	}

	if _, err := FormatNumber(".2z", 10, enUS); err == nil {
		t.Errorf("expected error for invalid specifier .2z")
	}
	if _, err := FormatNumber(".", 10, enUS); err == nil {
		t.Errorf("expected error for missing precision")
	}
}

func TestFormatPrefixAndPrecision(t *testing.T) {
	t.Parallel()

	enUS := EnUSFormat()
	got, err := FormatPrefix(",.1", 1e6, 2500000, enUS)
	if err != nil {
		t.Fatalf("FormatPrefix error: %v", err)
	}
	if got != "2.5M" {
		t.Errorf("FormatPrefix = %q, want 2.5M", got)
	}

	if p := PrecisionFixed(0.05); p != 2 {
		t.Errorf("PrecisionFixed(0.05) = %d, want 2", p)
	}
	if p := PrecisionFixed(5); p != 0 {
		t.Errorf("PrecisionFixed(5) = %d, want 0", p)
	}
	if p := PrecisionPrefix(1e5, 1e6); p != 1 {
		t.Errorf("PrecisionPrefix(1e5, 1e6) = %d, want 1", p)
	}
	if p := PrecisionRound(0.01, 1.01); p != 3 {
		t.Errorf("PrecisionRound(0.01, 1.01) = %d, want 3", p)
	}
}

func TestFormatAndParseTime(t *testing.T) {
	t.Parallel()

	ptBR := PtBRTimeFormat()
	enUS := EnUSTimeFormat()

	sp, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		sp = time.FixedZone("BRT", -3*3600)
	}

	// Civil date parsing must NOT shift backward in UTC-3.
	may1, err := ParseTime("%Y-%m-%d", "2026-05-01", sp, ptBR)
	if err != nil {
		t.Fatalf("ParseTime 2026-05-01: %v", err)
	}
	if may1.Year() != 2026 || may1.Month() != time.May || may1.Day() != 1 {
		t.Fatalf("civil date shifted: got %v", may1)
	}
	if got := FormatTime("%b/%y", may1, ptBR); got != "mai/26" {
		t.Errorf("FormatTime(%%b/%%y, 2026-05-01) = %q, want mai/26", got)
	}

	aug1, err := ParseTime("%Y-%m-%d", "2026-08-01", sp, ptBR)
	if err != nil {
		t.Fatalf("ParseTime 2026-08-01: %v", err)
	}
	if got := FormatTime("%b/%y", aug1, ptBR); got != "ago/26" {
		t.Errorf("FormatTime(%%b/%%y, 2026-08-01) = %q, want ago/26", got)
	}

	// Verify directives.
	ts := time.Date(2026, time.March, 5, 14, 7, 9, 123_000_000, time.UTC)
	dirCases := []struct {
		spec string
		loc  TimeFormatLocale
		want string
	}{
		{"%Y-%m-%d %H:%M:%S", ptBR, "2026-03-05 14:07:09"},
		{"%I:%M %p", enUS, "02:07 PM"},
		{"%e", enUS, " 5"},
		{"%-d", enUS, "5"},
		{"%a %A", ptBR, "qui quinta"},
		{"%b %B", ptBR, "mar março"},
		{"%j", enUS, "064"},
		{"%U %W", enUS, "09 09"},
		{"%x", ptBR, "05/03/2026"},
		{"%X", ptBR, "14:07:09"},
		{"%c", ptBR, "quinta,  5 de março de 2026. 14:07:09"},
		{"100%%", enUS, "100%"},
		{"%L", enUS, "123"},
	}
	for _, tc := range dirCases {
		if got := FormatTime(tc.spec, ts, tc.loc); got != tc.want {
			t.Errorf("FormatTime(%q) = %q, want %q", tc.spec, got, tc.want)
		}
	}

	// Parse round-trip with localized month and 12-hour clock.
	parsed, err := ParseTime("%d/%b/%Y %I:%M %p", "05/mar/2026 02:30 PM", time.UTC, ptBR)
	if err != nil {
		t.Fatalf("ParseTime localized: %v", err)
	}
	if parsed.Year() != 2026 || parsed.Month() != time.March || parsed.Day() != 5 || parsed.Hour() != 14 || parsed.Minute() != 30 {
		t.Errorf("unexpected parsed time: %v", parsed)
	}
}

func TestMultiTimeFormat(t *testing.T) {
	t.Parallel()

	ptBR := PtBRTimeFormat()
	cases := []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "2026"},
		{time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), "maio"},
		{time.Date(2026, 5, 3, 0, 0, 0, 0, time.UTC), "mai 03"}, // Sunday
		{time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC), "seg 04"}, // Monday
		{time.Date(2026, 5, 4, 15, 0, 0, 0, time.UTC), "03 PM"},
		{time.Date(2026, 5, 4, 15, 30, 0, 0, time.UTC), "03:30"},
		{time.Date(2026, 5, 4, 15, 30, 45, 0, time.UTC), ":45"},
		{time.Date(2026, 5, 4, 15, 30, 45, 250_000_000, time.UTC), ".250"},
	}
	for _, tc := range cases {
		if got := MultiUTCTimeFormat(tc.t, ptBR); got != tc.want {
			t.Errorf("MultiUTCTimeFormat(%v) = %q, want %q", tc.t, got, tc.want)
		}
	}
}
