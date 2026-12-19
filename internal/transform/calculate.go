package transform

import (
	"fmt"

	"github.com/alexrios/vego/internal/data"
	"github.com/alexrios/vego/internal/expr"
)

// Calculate evaluates a Vega expression Expr per row and stores the result in As.
type Calculate struct {
	Expr string
	As   string
	Env  expr.Env // optional FormatLocale, TimeLocale, Vars, Location
}

// Apply runs the Calculate transform.
func (c Calculate) Apply(table data.Table) (data.Table, error) {
	if c.Expr == "" {
		return nil, fmt.Errorf("calculate: missing expression")
	}
	if c.As == "" {
		return nil, fmt.Errorf("calculate: missing output field (as)")
	}

	prog, err := expr.Parse(c.Expr)
	if err != nil {
		return nil, fmt.Errorf("calculate: parse %q: %w", c.Expr, err)
	}

	out := make(data.Table, len(table))
	for i, r := range table {
		nr := r.Clone()
		env := c.Env
		env.Datum = map[string]any(nr)
		val, err := prog.Eval(env)
		if err != nil {
			return nil, fmt.Errorf("calculate row %d (%q): %w", i, c.Expr, err)
		}
		nr.Set(c.As, val)
		out[i] = nr
	}
	return out, nil
}
