// Package transform implements deterministic slice-based Vega-Lite v5 tabular
// transforms operating on data.Table.
package transform

import (
	"fmt"
	"strings"

	"github.com/alexrios/vego/internal/data"
)

// Step is a single deterministic tabular transform that takes an input table
// and returns a new transformed table without mutating input rows in place.
type Step interface {
	Apply(table data.Table) (data.Table, error)
}

// Run executes a sequence of transform steps in order on table.
func Run(table data.Table, steps ...Step) (data.Table, error) {
	cur := table
	var err error
	for i, step := range steps {
		if step == nil {
			continue
		}
		cur, err = step.Apply(cur)
		if err != nil {
			return nil, fmt.Errorf("transform step %d (%T): %w", i, step, err)
		}
	}
	return cur, nil
}

// groupBucket preserves deterministic first-seen encounter order of groups.
type groupBucket struct {
	key  string
	dims []any
	rows data.Table
}

// partitionTable partitions rows by groupBy fields, preserving encounter order
// for groups and row order within each group. If groupBy is empty, returns a
// single group containing all rows (or empty slice if table is empty).
func partitionTable(table data.Table, groupBy []string) []groupBucket {
	if len(table) == 0 {
		return nil
	}
	if len(groupBy) == 0 {
		return []groupBucket{{
			key:  "",
			rows: table,
		}}
	}

	idxByKey := make(map[string]int, len(table))
	groups := make([]groupBucket, 0, min(len(table), 64))
	var keyBuf strings.Builder

	for _, r := range table {
		keyBuf.Reset()
		dims := make([]any, len(groupBy))
		for i, f := range groupBy {
			v := r.Value(f)
			dims[i] = v
			if i > 0 {
				keyBuf.WriteByte('\x1f')
			}
			keyBuf.WriteString(data.ValueKey(v))
		}
		k := keyBuf.String()
		if idx, ok := idxByKey[k]; ok {
			groups[idx].rows = append(groups[idx].rows, r)
		} else {
			idxByKey[k] = len(groups)
			groups = append(groups, groupBucket{
				key:  k,
				dims: dims,
				rows: data.Table{r},
			})
		}
	}
	return groups
}
