package transform

import (
	"fmt"

	"github.com/alexrios/vego/internal/data"
)

// TimeUnit truncates temporal values in Field according to Unit and writes
// the truncated time.Time to As[0] (and optional bucket end time.Time to As[1]).
type TimeUnit struct {
	Field string
	Unit  string
	As    []string
}

// Apply runs the TimeUnit transform.
func (tu TimeUnit) Apply(table data.Table) (data.Table, error) {
	if tu.Field == "" {
		return nil, fmt.Errorf("timeUnit: missing field")
	}
	spec, err := data.ParseTimeUnit(tu.Unit)
	if err != nil {
		return nil, fmt.Errorf("timeUnit: %w", err)
	}

	outStart := tu.Unit + "_" + tu.Field
	outEnd := ""
	if len(tu.As) >= 1 && tu.As[0] != "" {
		outStart = tu.As[0]
	}
	if len(tu.As) >= 2 && tu.As[1] != "" {
		outEnd = tu.As[1]
	}

	out := make(data.Table, len(table))
	for i, r := range table {
		nr := r.Clone()
		if t, ok := r.Time(tu.Field); ok {
			trunc := spec.Truncate(t)
			nr.Set(outStart, trunc)
			if outEnd != "" {
				nr.Set(outEnd, spec.Next(trunc))
			}
		} else {
			nr.Set(outStart, nil)
			if outEnd != "" {
				nr.Set(outEnd, nil)
			}
		}
		out[i] = nr
	}
	return out, nil
}
