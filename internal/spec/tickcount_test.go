package spec

import (
	"encoding/json/v2"
	"testing"
)

func TestTickCountUnmarshal(t *testing.T) {
	t.Parallel()

	t.Run("number", func(t *testing.T) {
		t.Parallel()
		var ax AxisConfig
		if err := json.Unmarshal([]byte(`{"tickCount": 6}`), &ax); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ax.TickCount == nil || !ax.TickCount.Set {
			t.Fatalf("expected TickCount to be set, got %+v", ax.TickCount)
		}
		if ax.TickCount.Count != 6 || ax.TickCount.Interval != "" || ax.TickCount.Step != 0 {
			t.Errorf("got %+v, want Count=6 Interval=\"\" Step=0", ax.TickCount)
		}
	})

	t.Run("interval strings", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			raw  string
			want string
		}{
			{`{"tickCount": "second"}`, "second"},
			{`{"tickCount": "minute"}`, "minute"},
			{`{"tickCount": "hour"}`, "hour"},
			{`{"tickCount": "day"}`, "day"},
			{`{"tickCount": "week"}`, "week"},
			{`{"tickCount": "month"}`, "month"},
			{`{"tickCount": "year"}`, "year"},
			{`{"tickCount": "Month"}`, "month"},
			{`{"tickCount": " YEAR "}`, "year"},
		}
		for _, tc := range cases {
			var ax AxisConfig
			if err := json.Unmarshal([]byte(tc.raw), &ax); err != nil {
				t.Fatalf("unmarshal %s: %v", tc.raw, err)
			}
			if ax.TickCount == nil || !ax.TickCount.Set {
				t.Fatalf("expected TickCount set for %s", tc.raw)
			}
			if ax.TickCount.Interval != tc.want || ax.TickCount.Step != 1 {
				t.Errorf("%s: got interval=%q step=%d, want interval=%q step=1",
					tc.raw, ax.TickCount.Interval, ax.TickCount.Step, tc.want)
			}
		}
	})

	t.Run("interval object with and without step", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			raw      string
			interval string
			step     int
		}{
			{`{"tickCount": {"interval": "month", "step": 2}}`, "month", 2},
			{`{"tickCount": {"interval": "day"}}`, "day", 1},
			{`{"tickCount": {"interval": "week", "step": 0}}`, "week", 1},
			{`{"tickCount": {"interval": "year", "step": -3}}`, "year", 1},
			{`{"tickCount": {"interval": "Month", "step": 3}}`, "month", 3},
		}
		for _, tc := range cases {
			var ax AxisConfig
			if err := json.Unmarshal([]byte(tc.raw), &ax); err != nil {
				t.Fatalf("unmarshal %s: %v", tc.raw, err)
			}
			if ax.TickCount == nil || !ax.TickCount.Set {
				t.Fatalf("expected TickCount set for %s", tc.raw)
			}
			if ax.TickCount.Interval != tc.interval || ax.TickCount.Step != tc.step {
				t.Errorf("%s: got interval=%q step=%d, want interval=%q step=%d",
					tc.raw, ax.TickCount.Interval, ax.TickCount.Step, tc.interval, tc.step)
			}
		}
	})

	t.Run("null", func(t *testing.T) {
		t.Parallel()
		var tc TickCount
		if err := json.Unmarshal([]byte(`null`), &tc); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tc.Set {
			t.Errorf("expected Set=false for null, got %+v", tc)
		}
	})

	t.Run("invalid values", func(t *testing.T) {
		t.Parallel()
		invalids := []string{
			`{"tickCount": "fortnight"}`,
			`{"tickCount": ""}`,
			`{"tickCount": {}}`,
			`{"tickCount": {"interval": "bogus", "step": 2}}`,
			`{"tickCount": true}`,
			`{"tickCount": [1, 2]}`,
		}
		for _, raw := range invalids {
			var ax AxisConfig
			if err := json.Unmarshal([]byte(raw), &ax); err == nil {
				t.Errorf("expected error for %s, got %+v", raw, ax.TickCount)
			}
		}
	})

	t.Run("config merge preserves tickCount", func(t *testing.T) {
		t.Parallel()
		cfg, err := ParseConfig(map[string]any{
			"axisX": map[string]any{
				"tickCount": map[string]any{"interval": "month", "step": 2},
			},
		})
		if err != nil {
			t.Fatalf("ParseConfig: %v", err)
		}
		resolved := cfg.ResolveAxis("x", "bottom", "temporal", nil)
		if resolved.TickCount == nil || !resolved.TickCount.Set {
			t.Fatalf("expected resolved TickCount to be set")
		}
		if resolved.TickCount.Interval != "month" || resolved.TickCount.Step != 2 {
			t.Errorf("got %+v, want interval=month step=2", resolved.TickCount)
		}

		// Encoding-level override replaces config-level tickCount.
		enc := &AxisConfig{TickCount: &TickCount{Set: true, Count: 5}}
		resolved = cfg.ResolveAxis("x", "bottom", "temporal", enc)
		if resolved.TickCount == nil || resolved.TickCount.Count != 5 || resolved.TickCount.Interval != "" {
			t.Errorf("got %+v, want Count=5", resolved.TickCount)
		}
	})

	t.Run("marshal round trip", func(t *testing.T) {
		t.Parallel()
		cases := []TickCount{
			{Set: true, Count: 8},
			{Set: true, Interval: "month", Step: 1},
			{Set: true, Interval: "month", Step: 2},
		}
		for _, in := range cases {
			b, err := json.Marshal(in)
			if err != nil {
				t.Fatalf("marshal %+v: %v", in, err)
			}
			var out TickCount
			if err := json.Unmarshal(b, &out); err != nil {
				t.Fatalf("unmarshal %s: %v", b, err)
			}
			if out != in {
				t.Errorf("round-trip mismatch: got %+v, want %+v (json=%s)", out, in, b)
			}
		}
	})
}
