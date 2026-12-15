package load

import (
	"context"
	"database/sql"
	"iter"

	"github.com/andrewkittredge/prediction-market-graph-etl/internal/graph"
)

// datasetRows returns the rows of a dataset, each a map from field name to value.
// Those from Snowflake are streamed. An error ends the sequence.
func datasetRows(ctx context.Context, db *sql.DB, dataset graph.Dataset) iter.Seq2[map[string]any, error] {
	return func(yield func(map[string]any, error) bool) {
		if dataset.Rows != nil {
			for _, row := range dataset.Rows {
				if !yield(row, nil) {
					return
				}
			}
			return
		}

		result, err := db.QueryContext(ctx, dataset.Query)
		if err != nil {
			yield(nil, err)
			return
		}
		defer result.Close()
		columns, err := result.Columns()
		if err != nil {
			yield(nil, err)
			return
		}
		for result.Next() {
			record, err := scanRecord(result, columns)
			if !yield(record, err) || err != nil {
				return
			}
		}
		if err := result.Err(); err != nil {
			yield(nil, err)
		}
	}
}

// scanRecord returns the current row of rows as a map from column name to value,
// the form in which Cypher can refer to its fields by name. The columns are those
// of the query, in order. Values keep the type the driver gives them, and a SQL
// NULL is nil.
func scanRecord(rows *sql.Rows, columns []string) (map[string]any, error) {
	values := make([]any, len(columns))
	destinations := make([]any, len(columns))
	for i := range values {
		destinations[i] = &values[i]
	}
	if err := rows.Scan(destinations...); err != nil {
		return nil, err
	}
	record := make(map[string]any, len(columns))
	for i, column := range columns {
		record[column] = values[i]
	}
	return record, nil
}
