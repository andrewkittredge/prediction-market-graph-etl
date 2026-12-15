// Package load copies datasets into Neo4j.
package load

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"

	"github.com/andrewkittredge/prediction-market-graph-etl/internal/graph"
)

// database is the only one Neo4j Community Edition has.
const database = "neo4j"

// batchSize is how many rows go to Neo4j in one transaction.
const batchSize = 5000

// progressInterval is how often a long dataset reports how far it is.
const progressInterval = 30 * time.Second

// Datasets loads the datasets one after the other, since each links to nodes
// of those before it. It stops at the first failure, which leaves the graph
// incomplete.
func Datasets(ctx context.Context, db *sql.DB, to neo4j.Driver, datasets []graph.Dataset) error {
	for _, dataset := range datasets {
		started := time.Now()
		count, err := loadDataset(ctx, db, to, dataset)
		if err != nil {
			return fmt.Errorf("%s: after %d rows: %w", dataset.Name, count, err)
		}
		log.Printf("%s: %d rows in %s", dataset.Name, count, time.Since(started).Round(time.Second))
	}
	return nil
}

// loadDataset copies the rows of one dataset into the graph, holding one batch
// in memory at a time. It returns the number of rows written, and fails if a row
// links to a node that is not in the graph.
func loadDataset(ctx context.Context, db *sql.DB, to neo4j.Driver, dataset graph.Dataset) (int, error) {
	count := 0
	reported := time.Now()
	batch := make([]map[string]any, 0, batchSize)
	write := func() error {
		handled, err := writeBatch(ctx, to, dataset.Cypher, batch)
		if err != nil {
			return err
		}
		if handled != len(batch) {
			return fmt.Errorf("%d of %d rows link to a node that is not in the graph", len(batch)-handled, len(batch))
		}
		count += len(batch)
		batch = batch[:0]
		if time.Since(reported) >= progressInterval {
			log.Printf("%s: %d rows so far", dataset.Name, count)
			reported = time.Now()
		}
		return nil
	}

	for row, err := range datasetRows(ctx, db, dataset) {
		if err != nil {
			return count, err
		}
		batch = append(batch, row)
		if len(batch) == batchSize {
			if err := write(); err != nil {
				return count, err
			}
		}
	}
	if len(batch) == 0 {
		return count, nil
	}
	return count, write()
}

// writeBatch runs the Cypher with the rows as $rows, in one transaction, and
// returns the number in the "handled" column of its one result.
func writeBatch(ctx context.Context, to neo4j.Driver, cypher string, rows []map[string]any) (int, error) {
	result, err := neo4j.ExecuteQuery(ctx, to, cypher, map[string]any{"rows": rows},
		neo4j.EagerResultTransformer, neo4j.ExecuteQueryWithDatabase(database))
	if err != nil {
		return 0, err
	}
	if len(result.Records) != 1 {
		return 0, fmt.Errorf("the statement returned %d records, want 1", len(result.Records))
	}
	handled, _, err := neo4j.GetRecordValue[int64](result.Records[0], "handled")
	return int(handled), err
}
