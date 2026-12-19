package scale

import (
	"math"
	"testing"
	"time"
)

func TestTimeTicksInterval(t *testing.T) {
	t.Parallel()

	t.Run("month step 1", func(t *testing.T) {
		t.Parallel()
		ts, err := NewTime(TimeOptions{
			UTC: true,
			Domain: [2]time.Time{
				time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
			},
			Range: [2]float64{0, 500},
		})
		if err != nil {
			t.Fatalf("NewTime: %v", err)
		}
		ticks := ts.TicksInterval("month", 1)
		if len(ticks) != 6 {
			t.Fatalf("got %d ticks (%v), want 6", len(ticks), ticks)
		}
		for i, tk := range ticks {
			want := time.Date(2025, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC)
			if !tk.Equal(want) {
				t.Errorf("tick[%d] = %v, want %v", i, tk, want)
			}
		}
	})

	t.Run("month step 2", func(t *testing.T) {
		t.Parallel()
		ts, err := NewTime(TimeOptions{
			UTC: true,
			Domain: [2]time.Time{
				time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
			},
			Range: [2]float64{0, 500},
		})
		if err != nil {
			t.Fatalf("NewTime: %v", err)
		}
		ticks := ts.TicksInterval("month", 2)
		wantMonths := []time.Month{time.January, time.March, time.May, time.July, time.September, time.November}
		if len(ticks) != len(wantMonths) {
			t.Fatalf("got %d ticks (%v), want %d", len(ticks), ticks, len(wantMonths))
		}
		for i, m := range wantMonths {
			want := time.Date(2025, m, 1, 0, 0, 0, 0, time.UTC)
			if !ticks[i].Equal(want) {
				t.Errorf("tick[%d] = %v, want %v", i, ticks[i], want)
			}
		}
	})

	t.Run("day and year respect domain bounds", func(t *testing.T) {
		t.Parallel()
		tsDay, err := NewTime(TimeOptions{
			UTC: true,
			Domain: [2]time.Time{
				time.Date(2025, 3, 10, 12, 0, 0, 0, time.UTC),
				time.Date(2025, 3, 13, 6, 0, 0, 0, time.UTC),
			},
			Range: [2]float64{0, 300},
		})
		if err != nil {
			t.Fatalf("NewTime: %v", err)
		}
		dayTicks := tsDay.TicksInterval("day", 0) // step <= 0 defaults to 1
		if len(dayTicks) != 3 {
			t.Fatalf("got %d day ticks (%v), want 3 (Mar 11, 12, 13)", len(dayTicks), dayTicks)
		}
		if dayTicks[0].Day() != 11 || dayTicks[2].Day() != 13 {
			t.Errorf("unexpected day ticks: %v", dayTicks)
		}

		tsYear, err := NewTime(TimeOptions{
			UTC: true,
			Domain: [2]time.Time{
				time.Date(2022, 6, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
			},
			Range: [2]float64{0, 400},
		})
		if err != nil {
			t.Fatalf("NewTime: %v", err)
		}
		yearTicks := tsYear.TicksInterval("year", 1)
		wantYears := []int{2023, 2024, 2025, 2026}
		if len(yearTicks) != len(wantYears) {
			t.Fatalf("got %d year ticks (%v), want %d", len(yearTicks), yearTicks, len(wantYears))
		}
		for i, y := range wantYears {
			if yearTicks[i].Year() != y {
				t.Errorf("yearTicks[%d] = %v, want year %d", i, yearTicks[i], y)
			}
		}
	})

	t.Run("unknown interval returns nil", func(t *testing.T) {
		t.Parallel()
		ts, err := NewTime(TimeOptions{
			UTC: true,
			Domain: [2]time.Time{
				time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
			},
			Range: [2]float64{0, 300},
		})
		if err != nil {
			t.Fatalf("NewTime: %v", err)
		}
		if got := ts.TicksInterval("fortnight", 1); got != nil {
			t.Errorf("expected nil for unknown interval, got %v", got)
		}
	})
}

func TestTimePadding(t *testing.T) {
	t.Parallel()

	d0 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	d1 := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)

	t.Run("insets normal range symmetrically", func(t *testing.T) {
		t.Parallel()
		ts, err := NewTime(TimeOptions{
			UTC:     true,
			Domain:  [2]time.Time{d0, d1},
			Range:   [2]float64{0, 300},
			Padding: 15,
		})
		if err != nil {
			t.Fatalf("NewTime: %v", err)
		}
		if got := ts.Scale(d0); math.Abs(got-15) > 1e-9 {
			t.Errorf("Scale(d0) = %v, want 15", got)
		}
		if got := ts.Scale(d1); math.Abs(got-285) > 1e-9 {
			t.Errorf("Scale(d1) = %v, want 285", got)
		}
		if got := ts.Invert(15); !got.Equal(d0) {
			t.Errorf("Invert(15) = %v, want %v", got, d0)
		}
		if got := ts.Invert(285); !got.Equal(d1) {
			t.Errorf("Invert(285) = %v, want %v", got, d1)
		}
	})

	t.Run("insets reversed range symmetrically", func(t *testing.T) {
		t.Parallel()
		ts, err := NewTime(TimeOptions{
			UTC:     true,
			Domain:  [2]time.Time{d0, d1},
			Range:   [2]float64{200, 0},
			Padding: 10,
		})
		if err != nil {
			t.Fatalf("NewTime: %v", err)
		}
		if got := ts.Scale(d0); math.Abs(got-190) > 1e-9 {
			t.Errorf("Scale(d0) = %v, want 190", got)
		}
		if got := ts.Scale(d1); math.Abs(got-10) > 1e-9 {
			t.Errorf("Scale(d1) = %v, want 10", got)
		}
	})

	t.Run("ignores padding when span <= 2*padding", func(t *testing.T) {
		t.Parallel()
		ts, err := NewTime(TimeOptions{
			UTC:     true,
			Domain:  [2]time.Time{d0, d1},
			Range:   [2]float64{0, 20},
			Padding: 10,
		})
		if err != nil {
			t.Fatalf("NewTime: %v", err)
		}
		if got := ts.Scale(d0); math.Abs(got-0) > 1e-9 {
			t.Errorf("Scale(d0) = %v, want 0", got)
		}
		if got := ts.Scale(d1); math.Abs(got-20) > 1e-9 {
			t.Errorf("Scale(d1) = %v, want 20", got)
		}
	})
}
