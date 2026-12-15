package graph

import (
	"regexp"
	"testing"
)

// Whatever the Cypher creates has to be described, and nothing else.
func TestDocumentationMatchesTheGraph(t *testing.T) {
	label := regexp.MustCompile(`\(\w*((?::\w+)+)`)
	relationship := regexp.MustCompile(`\[:(\w+)\]`)
	name := regexp.MustCompile(`\w+`)

	labels, relationships := map[string]bool{}, map[string]bool{}
	for _, dataset := range append(Whole(true).Datasets, WikidataDatasets(nil, nil)...) {
		for _, match := range label.FindAllStringSubmatch(dataset.Cypher, -1) {
			for _, found := range name.FindAllString(match[1], -1) {
				labels[found] = true
			}
		}
		for _, match := range relationship.FindAllStringSubmatch(dataset.Cypher, -1) {
			relationships[match[1]] = true
		}
	}
	for _, found := range WikidataRelationships {
		relationships[found] = true
	}

	describedLabels, describedRelationships := map[string]bool{}, map[string]bool{}
	for _, node := range nodeDocs {
		describedLabels[node.label] = true
	}
	for _, doc := range relationshipDocs {
		describedRelationships[doc.name] = true
		for _, end := range append(append([]string{}, doc.from...), doc.to...) {
			if !labels[end] {
				t.Errorf("%s is described with the label %s, which is not in the graph", doc.name, end)
			}
		}
	}
	compareNames(t, "label", labels, describedLabels)
	compareNames(t, "relationship type", relationships, describedRelationships)
}

// The properties a dataset sets from its rows are the ones written as ".name" or
// "name:" in a map projection, or "variable.name =" in a SET.
func TestDocumentationCoversTheProperties(t *testing.T) {
	described := map[string]bool{}
	for _, node := range nodeDocs {
		for _, property := range node.properties {
			described[property.name] = true
		}
	}
	projection := regexp.MustCompile(`(?s)SET \w+ = row \{(.*?)\n?\}`)
	projected := regexp.MustCompile(`(?:^|[\s,])(?:\.(\w+)|(\w+):)`)
	assigned := regexp.MustCompile(`\b\w+\.(\w+) = `)
	for _, dataset := range append(Whole(true).Datasets, WikidataDatasets(nil, nil)...) {
		var names []string
		for _, body := range projection.FindAllStringSubmatch(dataset.Cypher, -1) {
			for _, match := range projected.FindAllStringSubmatch(body[1], -1) {
				names = append(names, match[1]+match[2])
			}
		}
		for _, match := range assigned.FindAllStringSubmatch(dataset.Cypher, -1) {
			names = append(names, match[1])
		}
		for _, name := range names {
			if !described[name] {
				t.Errorf("%s: sets the property %q, which is not described", dataset.Name, name)
			}
		}
	}
}

func compareNames(t *testing.T, kind string, inGraph, described map[string]bool) {
	t.Helper()
	for name := range inGraph {
		if !described[name] {
			t.Errorf("the %s %s is not described", kind, name)
		}
	}
	for name := range described {
		if !inGraph[name] {
			t.Errorf("the %s %s is described but not in the graph", kind, name)
		}
	}
}
