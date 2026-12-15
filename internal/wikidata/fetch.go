package wikidata

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"maps"
	"slices"

	"github.com/andrewkittredge/prediction-market-graph-etl/internal/graph"
	"github.com/andrewkittredge/prediction-market-graph-etl/internal/snowflake"
)

// Fetch returns the datasets with what Wikidata says about the entities in the
// graph, whose ids it reads from Snowflake.
func Fetch(ctx context.Context, db *sql.DB) ([]graph.Dataset, error) {
	ids, err := snowflake.Strings(ctx, db, graph.EntityIDsQuery)
	if err != nil {
		return nil, fmt.Errorf("reading the entity ids: %w", err)
	}
	client := NewClient()
	summaries, err := client.Summaries(ctx, ids)
	if err != nil {
		return nil, err
	}
	properties := slices.Sorted(maps.Keys(graph.WikidataRelationships))
	statements, err := client.Statements(ctx, ids, properties)
	if err != nil {
		return nil, err
	}
	log.Printf("Wikidata: %d entities, %d summaries, %d statements", len(ids), len(summaries), len(statements))
	return graph.WikidataDatasets(summaryRows(summaries), statementRows(statements)), nil
}

// summaryRows returns the summaries as rows for graph.WikidataDatasets. What is not
// known is nil.
func summaryRows(summaries []Summary) []map[string]any {
	rows := make([]map[string]any, 0, len(summaries))
	for _, summary := range summaries {
		row := map[string]any{"qid": summary.ID, "description": nil, "inceptionYear": nil}
		if summary.Description != "" {
			row["description"] = summary.Description
		}
		if summary.InceptionYear != 0 {
			row["inceptionYear"] = summary.InceptionYear
		}
		rows = append(rows, row)
	}
	return rows
}

// statementRows returns the statements as rows for graph.WikidataDatasets. They must
// be of the properties in graph.WikidataRelationships.
func statementRows(statements []Statement) []map[string]any {
	rows := make([]map[string]any, 0, len(statements))
	for _, statement := range statements {
		row := map[string]any{
			"qid":          statement.ID,
			"relationship": graph.WikidataRelationships[statement.Property],
			"valueQid":     statement.ValueID,
			"valueName":    nil,
		}
		if statement.ValueName != "" {
			row["valueName"] = statement.ValueName
		}
		rows = append(rows, row)
	}
	return rows
}
