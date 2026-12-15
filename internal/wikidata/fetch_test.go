package wikidata

import (
	"reflect"
	"regexp"
	"testing"

	"github.com/andrewkittredge/prediction-market-graph-etl/internal/graph"
)

func TestRowsHaveTheFieldsOfTheCypher(t *testing.T) {
	rowField := regexp.MustCompile(`\brow\.(\w+)`)
	datasets := graph.WikidataDatasets(
		summaryRows([]Summary{{ID: "Q1", Description: "a company"}}),
		statementRows([]Statement{{ID: "Q1", Property: "P169", ValueID: "Q2", ValueName: "Somebody"}}),
	)
	want := [][]map[string]any{
		{{"qid": "Q1", "description": "a company", "inceptionYear": nil}},
		{{"qid": "Q1", "relationship": "CEO", "valueQid": "Q2", "valueName": "Somebody"}},
	}
	for i, dataset := range datasets {
		if !reflect.DeepEqual(dataset.Rows, want[i]) {
			t.Errorf("%s: got rows %v, want %v", dataset.Name, dataset.Rows, want[i])
		}
		for _, match := range rowField.FindAllStringSubmatch(dataset.Cypher, -1) {
			if _, found := dataset.Rows[0][match[1]]; !found {
				t.Errorf("%s: the Cypher uses %q, which the rows do not have", dataset.Name, match[1])
			}
		}
	}
}
