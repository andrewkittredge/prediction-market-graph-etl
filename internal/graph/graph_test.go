package graph

import (
	"regexp"
	"strings"
	"testing"
)

var (
	columnAlias  = regexp.MustCompile(`AS "(\w+)"`)
	rowField     = regexp.MustCompile(`\brow\.(\w+)`)
	rowShorthand = regexp.MustCompile(`[{,\s]\.(\w+)`)
	// newNode matches the variable and the first label of a node that is created.
	newNode = regexp.MustCompile(`(?:CREATE|MERGE) .*?\((\w+):(\w+)(?::\w+)*(?: \{[^}]*\})?\)`)
)

// A field missing from the query would be null in every row, and a column
// missing from the Cypher would be fetched for nothing. Neither is an error
// when it runs.
func TestCypherUsesTheColumnsOfTheQuery(t *testing.T) {
	for _, dataset := range Whole(true).Datasets {
		if dataset.Rows != nil {
			continue // not from a query
		}
		t.Run(dataset.Name, func(t *testing.T) {
			selected := map[string]bool{}
			for _, match := range columnAlias.FindAllStringSubmatch(dataset.Query, -1) {
				selected[match[1]] = true
			}
			used := map[string]bool{}
			for _, pattern := range []*regexp.Regexp{rowField, rowShorthand} {
				for _, match := range pattern.FindAllStringSubmatch(dataset.Cypher, -1) {
					used[match[1]] = true
				}
			}
			for field := range used {
				if !selected[field] {
					t.Errorf("the Cypher uses %q, which the query does not select", field)
				}
			}
			for field := range selected {
				if !used[field] {
					t.Errorf("the query selects %q, which the Cypher does not use", field)
				}
			}
		})
	}
}

func TestNodesAreLinkedToTheirSource(t *testing.T) {
	for _, dataset := range append(Whole(true).Datasets, WikidataDatasets(nil, nil)...) {
		for _, match := range newNode.FindAllStringSubmatch(dataset.Cypher, -1) {
			variable, label := match[1], match[2]
			if label == "DataSource" || label == "Documentation" {
				continue
			}
			link := regexp.MustCompile(`\(` + variable + `(:[\w:]+)?\)-\[:FROM_SOURCE\]->\(source\)`)
			if !link.MatchString(dataset.Cypher) {
				t.Errorf("%s: creates %s nodes without a FROM_SOURCE", dataset.Name, label)
			}
		}
	}
}

// A label missing from the deletes would leave the old nodes beside the new ones.
func TestSECDeletesEveryLabelItCreates(t *testing.T) {
	part := SEC()
	deletes := strings.Join(part.Deletes, "\n")
	for _, dataset := range part.Datasets {
		for _, match := range newNode.FindAllStringSubmatch(dataset.Cypher, -1) {
			label := match[2]
			if label == "DataSource" {
				continue
			}
			if !regexp.MustCompile(`[:|]` + label + `\b`).MatchString(deletes) {
				t.Errorf("%s: creates %s nodes, which SEC().Deletes does not delete", dataset.Name, label)
			}
		}
	}
}

func TestWholeLeavesOutPricesUnlessAsked(t *testing.T) {
	without, with := Whole(false).Datasets, Whole(true).Datasets
	for _, dataset := range without {
		if dataset.Name == prices.Name {
			t.Errorf("Whole(false) includes %q", dataset.Name)
		}
	}
	if got, want := len(with), len(without)+1; got != want {
		t.Errorf("Whole(true) has %d datasets, want %d", got, want)
	}
}
