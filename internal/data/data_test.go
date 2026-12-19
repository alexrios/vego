package data

import (
	"strings"
	"testing"
	"time"

	"github.com/alexrios/vego/internal/format"
)

func TestRowNestedAndOrderedAccess(t *testing.T) {
	r := Row{
		"b": 2,
		"a": 1,
		"properties": map[string]any{
			"taxa": 78.4,
			"meta": map[string]any{"nome": "Sudeste"},
		},
		"dotted.key": "direct",
	}

	keys := r.Keys()
	wantKeys := []string{"a", "b", "dotted.key", "properties"}
	if len(keys) != len(wantKeys) {
		t.Fatalf("Keys() = %v, want %v", keys, wantKeys)
	}
	for i := range wantKeys {
		if keys[i] != wantKeys[i] {
			t.Fatalf("Keys()[%d] = %q, want %q", i, keys[i], wantKeys[i])
		}
	}

	if v, ok := r.Float("properties.taxa"); !ok || v != 78.4 {
		t.Fatalf("Float(properties.taxa) = (%v, %v), want (78.4, true)", v, ok)
	}
	if s, ok := r.String("properties.meta.nome"); !ok || s != "Sudeste" {
		t.Fatalf("String(properties.meta.nome) = (%q, %v), want (Sudeste, true)", s, ok)
	}
	if s, ok := r.String("dotted.key"); !ok || s != "direct" {
		t.Fatalf("String(dotted.key) = (%q, %v), want (direct, true)", s, ok)
	}
	if s, ok := r.String("properties['meta']['nome']"); !ok || s != "Sudeste" {
		t.Fatalf("bracket path = (%q, %v), want (Sudeste, true)", s, ok)
	}
}

func TestLoadCSVDateCivilNoShift(t *testing.T) {
	csvData := "mes,mau,ativo\n2026-03-01,10000,true\n2026-04-01,10450,true\n2026-05-01,10800,false\n2026-08-01,11300,true\n"
	tbl, err := LoadCSV(strings.NewReader(csvData), ',', &FormatSpec{
		Type: "csv",
		Parse: map[string]string{
			"mes": "date:'%Y-%m-%d'",
		},
	})
	if err != nil {
		t.Fatalf("LoadCSV failed: %v", err)
	}
	if len(tbl) != 4 {
		t.Fatalf("got %d rows, want 4", len(tbl))
	}

	// Verify 2026-03-01 NEVER shifts to Feb 28 in America/Sao_Paulo (UTC-3) or UTC.
	tm, ok := tbl[0].Time("mes")
	if !ok {
		t.Fatalf("row 0 mes is not time.Time: %T %v", tbl[0]["mes"], tbl[0]["mes"])
	}
	if tm.Year() != 2026 || tm.Month() != time.March || tm.Day() != 1 {
		t.Fatalf("2026-03-01 shifted to %v (loc=%v)", tm, tm.Location())
	}
	if tm.Location() != time.Local {
		t.Fatalf("expected time.Local, got %v", tm.Location())
	}

	// Verify formatting in pt-BR produces mar/26, mai/26, ago/26.
	ptBR := format.PtBRTimeFormat()
	if got := format.FormatTime("%b/%y", tm, ptBR); got != "mar/26" {
		t.Fatalf("FormatTime(mar) = %q, want mar/26", got)
	}
	tmMay, _ := tbl[2].Time("mes")
	if got := format.FormatTime("%b/%y", tmMay, ptBR); got != "mai/26" {
		t.Fatalf("FormatTime(mai) = %q, want mai/26", got)
	}
	tmAug, _ := tbl[3].Time("mes")
	if got := format.FormatTime("%b/%y", tmAug, ptBR); got != "ago/26" {
		t.Fatalf("FormatTime(ago) = %q, want ago/26", got)
	}

	// Verify auto-inferred number & boolean columns.
	if v, ok := tbl[0].Float("mau"); !ok || v != 10000 {
		t.Fatalf("mau = (%v, %v), want (10000, true)", v, ok)
	}
	if b, ok := tbl[2].Bool("ativo"); !ok || b {
		t.Fatalf("ativo = (%v, %v), want (false, true)", b, ok)
	}
}

func TestParseUTCDirective(t *testing.T) {
	tbl, err := LoadValues([]map[string]any{
		{"ts": "2026-03-01T12:30:00", "num": "42.5", "flag": "true"},
	}, &FormatSpec{
		Parse: map[string]string{
			"ts":   "utc:'%Y-%m-%dT%H:%M:%S'",
			"num":  "number",
			"flag": "boolean",
		},
	})
	if err != nil {
		t.Fatalf("LoadValues failed: %v", err)
	}
	tm, ok := tbl[0].Time("ts")
	if !ok {
		t.Fatalf("expected time.Time, got %T", tbl[0]["ts"])
	}
	if tm.Location() != time.UTC || tm.Year() != 2026 || tm.Month() != time.March || tm.Day() != 1 || tm.Hour() != 12 || tm.Minute() != 30 {
		t.Fatalf("unexpected UTC parsed time: %v", tm)
	}
	if v, ok := tbl[0].Float("num"); !ok || v != 42.5 {
		t.Fatalf("num = (%v, %v), want 42.5", v, ok)
	}
	if b, ok := tbl[0].Bool("flag"); !ok || !b {
		t.Fatalf("flag = (%v, %v), want true", b, ok)
	}
}

func TestLoadTSVAndJSONProperty(t *testing.T) {
	tsv := "k\tv\nalpha\t10\nbeta\t20\n"
	tbl, err := LoadBytes([]byte(tsv), &FormatSpec{Type: "tsv"})
	if err != nil {
		t.Fatalf("LoadBytes TSV failed: %v", err)
	}
	if len(tbl) != 2 || tbl[1]["k"] != "beta" || tbl[1]["v"] != 20.0 {
		t.Fatalf("unexpected TSV table: %+v", tbl)
	}

	rawJSON := `{"meta":{"count":2},"payload":{"rows":[{"id":"a","x":1},{"id":"b","x":2}]}}`
	tbl2, err := LoadBytes([]byte(rawJSON), &FormatSpec{Type: "json", Property: "payload.rows"})
	if err != nil {
		t.Fatalf("LoadBytes JSON property failed: %v", err)
	}
	if len(tbl2) != 2 || tbl2[0]["id"] != "a" || tbl2[1]["x"] != 2.0 {
		t.Fatalf("unexpected JSON property table: %+v", tbl2)
	}
}

func TestApplyParseTemporalAuto(t *testing.T) {
	tbl := Table{
		{"d": "2026-03-01", "v": 1},
		{"d": "2026-08-15", "v": 2},
	}
	if err := ApplyParse(tbl, nil, []string{"d"}, format.EnUSTimeFormat()); err != nil {
		t.Fatalf("ApplyParse temporal failed: %v", err)
	}
	t0, ok := tbl[0].Time("d")
	if !ok || t0.Year() != 2026 || t0.Month() != time.March || t0.Day() != 1 {
		t.Fatalf("t0 = %v (ok=%v), want 2026-03-01", t0, ok)
	}
}

func TestTimeUnitTruncationAndChronologicalOrder(t *testing.T) {
	// Parse March..August 2026 civil dates.
	dates := []string{"2026-08-19", "2026-03-15", "2026-05-02", "2026-04-28"}
	var truncated []time.Time
	for _, s := range dates {
		tm, ok := ParseISOAuto(s)
		if !ok {
			t.Fatalf("ParseISOAuto(%q) failed", s)
		}
		tr, err := TruncateTime(tm, "yearmonth")
		if err != nil {
			t.Fatalf("TruncateTime failed: %v", err)
		}
		if tr.Day() != 1 || tr.Hour() != 0 {
			t.Fatalf("yearmonth did not truncate day/hour: %v", tr)
		}
		truncated = append(truncated, tr)
	}

	// Chronological comparison via CompareValues must put March < April < May < August.
	if CompareValues(truncated[1], truncated[3]) >= 0 {
		t.Fatalf("March should sort before April")
	}
	if CompareValues(truncated[3], truncated[2]) >= 0 {
		t.Fatalf("April should sort before May")
	}
	if CompareValues(truncated[2], truncated[0]) >= 0 {
		t.Fatalf("May should sort before August")
	}

	// Check UTC variant vs local variant.
	utcInput := time.Date(2026, 3, 1, 1, 30, 0, 0, time.UTC)
	trUTC, err := TruncateTime(utcInput, "utcyearmonthdate")
	if err != nil {
		t.Fatalf("utcyearmonthdate failed: %v", err)
	}
	if trUTC.Location() != time.UTC || trUTC.Day() != 1 || trUTC.Hour() != 0 {
		t.Fatalf("utcyearmonthdate = %v, want 2026-03-01 00:00:00 UTC", trUTC)
	}

	// Check quarter, day, hours, minutes, seconds.
	sample := time.Date(2026, 11, 18, 14, 37, 49, 0, time.Local) // Wednesday
	cases := []struct {
		unit  string
		check func(time.Time) bool
	}{
		{"year", func(x time.Time) bool { return x.Year() == 2026 && x.Month() == 1 && x.Day() == 1 }},
		{"yearquarter", func(x time.Time) bool { return x.Year() == 2026 && x.Month() == 10 && x.Day() == 1 }},
		{"quarter", func(x time.Time) bool { return x.Year() == 2012 && x.Month() == 10 && x.Day() == 1 }},
		{"month", func(x time.Time) bool { return x.Year() == 2012 && x.Month() == 11 && x.Day() == 1 }},
		{"date", func(x time.Time) bool { return x.Year() == 2012 && x.Month() == 1 && x.Day() == 18 }},
		{"day", func(x time.Time) bool { return x.Year() == 2012 && x.Month() == 1 && x.Day() == 4 }}, // Wed = 3 -> Jan 4, 2012
		{"hours", func(x time.Time) bool { return x.Year() == 2012 && x.Hour() == 14 && x.Minute() == 0 }},
		{"minutes", func(x time.Time) bool {
			return x.Year() == 2012 && x.Hour() == 0 && x.Minute() == 37 && x.Second() == 0
		}},
		{"seconds", func(x time.Time) bool { return x.Year() == 2012 && x.Second() == 49 }},
	}
	for _, tc := range cases {
		got, err := TruncateTime(sample, tc.unit)
		if err != nil {
			t.Fatalf("TruncateTime(%q) error: %v", tc.unit, err)
		}
		if !tc.check(got) {
			t.Errorf("TruncateTime(%q) = %v, failed expectation", tc.unit, got)
		}
	}
}

func TestLoadGeoJSONAndTopoJSON(t *testing.T) {
	geojson := `{
		"type": "FeatureCollection",
		"features": [
			{"type": "Feature", "properties": {"regiao": "Sul", "taxa": 69.1}, "geometry": {"type": "Point", "coordinates": [-51.2, -30.0]}}
		]
	}`
	tbl, err := LoadBytes([]byte(geojson), &FormatSpec{Type: "json", Property: "features"})
	if err != nil {
		t.Fatalf("LoadBytes GeoJSON failed: %v", err)
	}
	if len(tbl) != 1 {
		t.Fatalf("got %d rows, want 1", len(tbl))
	}
	if v, ok := tbl[0].Float("properties.taxa"); !ok || v != 69.1 {
		t.Fatalf("properties.taxa = (%v, %v), want 69.1", v, ok)
	}

	topo := `{
		"type": "Topology",
		"transform": {"scale": [1, 1], "translate": [-70, -35]},
		"objects": {
			"regioes": {
				"type": "GeometryCollection",
				"geometries": [
					{"type": "Polygon", "id": "Sul", "properties": {"nome": "Sul"}, "arcs": [[0]]}
				]
			}
		},
		"arcs": [[[14, 2], [0, 8], [10, 0], [0, -8], [-10, 0]]]
	}`
	tblTopo, err := LoadBytes([]byte(topo), &FormatSpec{Type: "topojson", Feature: "regioes"})
	if err != nil {
		t.Fatalf("LoadBytes TopoJSON failed: %v", err)
	}
	if len(tblTopo) != 1 {
		t.Fatalf("got %d topo features, want 1", len(tblTopo))
	}
	if s, ok := tblTopo[0].String("properties.nome"); !ok || s != "Sul" {
		t.Fatalf("topo properties.nome = (%q, %v), want Sul", s, ok)
	}
}
