// Package wikidata reads what Wikidata says about items, from its public SPARQL
// endpoint.
package wikidata

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	endpoint  = "https://query.wikidata.org/sparql"
	userAgent = "graph-etl/1.0"

	// entityPrefix is what the IRI of an item or property has before its id.
	entityPrefix = "http://www.wikidata.org/entity/"

	// batchSize is how many items one query asks about. The service stops a
	// query after a minute.
	batchSize = 150
)

// Client queries Wikidata.
type Client struct {
	endpoint  string
	http      *http.Client
	firstWait time.Duration
}

// NewClient returns a client for the public endpoint.
func NewClient() *Client {
	return &Client{
		endpoint:  endpoint,
		http:      &http.Client{Timeout: 90 * time.Second},
		firstWait: 2 * time.Second,
	}
}

// Summary is what Wikidata says about an item in plain values.
type Summary struct {
	ID string
	// Description is the one-line English description, empty if there is none.
	Description string
	// InceptionYear is the year it was founded, 0 if that is not known. It is only
	// the year because for many items Wikidata knows no more.
	InceptionYear int
}

// Statement links an item to another one.
type Statement struct {
	ID       string
	Property string // "P169"
	ValueID  string
	// ValueName is the English name of the value, empty if it has none.
	ValueName string
}

// Summaries returns a summary of each item. Items that Wikidata says neither
// thing about are left out, as are ids that have been merged into another.
func (c *Client) Summaries(ctx context.Context, ids []string) ([]Summary, error) {
	var summaries []Summary
	done := 0
	for batch := range slices.Chunk(ids, batchSize) {
		rows, err := c.query(ctx, summariesSPARQL(batch))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			summary := Summary{
				ID:          entityID(row["item"].Value),
				Description: row["description"].Value,
			}
			if year := row["inceptionYear"].Value; year != "" {
				if summary.InceptionYear, err = strconv.Atoi(year); err != nil {
					return nil, fmt.Errorf("inception of %s: %w", summary.ID, err)
				}
			}
			if summary.Description != "" || summary.InceptionYear != 0 {
				summaries = append(summaries, summary)
			}
		}
		done += len(batch)
		log.Printf("Wikidata summaries: %d of %d entities", done, len(ids))
	}
	return summaries, nil
}

// Statements returns the statements that hold today about the items, for those
// of the properties whose values are items themselves.
func (c *Client) Statements(ctx context.Context, ids, properties []string) ([]Statement, error) {
	var statements []Statement
	done := 0
	for batch := range slices.Chunk(ids, batchSize) {
		rows, err := c.query(ctx, statementsSPARQL(batch, properties))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			statement := Statement{
				ID:        entityID(row["item"].Value),
				Property:  entityID(row["property"].Value),
				ValueID:   entityID(row["value"].Value),
				ValueName: row["valueLabel"].Value,
			}
			// "Unknown value" is an IRI too, but not that of an item.
			if !strings.HasPrefix(statement.ValueID, "Q") {
				continue
			}
			// The label service names an item without a label after its id.
			if statement.ValueName == statement.ValueID {
				statement.ValueName = ""
			}
			statements = append(statements, statement)
		}
		done += len(batch)
		log.Printf("Wikidata statements: %d of %d entities", done, len(ids))
	}
	return statements, nil
}

// summariesSPARQL asks for the items' descriptions and inceptions (P571).
func summariesSPARQL(ids []string) string {
	return `SELECT ?item (SAMPLE(?text) AS ?description) (MIN(YEAR(?inception)) AS ?inceptionYear) WHERE {
  VALUES ?item { ` + prefixed(ids) + ` }
  OPTIONAL { ?item schema:description ?text . FILTER(LANG(?text) = "en") }
  OPTIONAL { ?item wdt:P571 ?inception . FILTER(DATATYPE(?inception) = xsd:dateTime) }
}
GROUP BY ?item`
}

// statementsSPARQL asks for the items' statements. It goes through the statement
// nodes and not the simpler wdt: properties, because those also return what is
// over: former chief executives, say, whose statements have an end time (P582).
func statementsSPARQL(ids, properties []string) string {
	return `SELECT DISTINCT ?item ?property ?value ?valueLabel WHERE {
  VALUES ?item { ` + prefixed(ids) + ` }
  VALUES ?property { ` + prefixed(properties) + ` }
  ?property wikibase:claim ?claim ; wikibase:statementProperty ?statementProperty .
  ?item ?claim ?statement .
  ?statement a wikibase:BestRank ; ?statementProperty ?value .
  FILTER NOT EXISTS { ?statement pq:P582 ?ended }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en,mul". }
}`
}

// prefixed lists the ids the way SPARQL refers to them: "wd:Q312 wd:Q95".
func prefixed(ids []string) string {
	return "wd:" + strings.Join(ids, " wd:")
}

// entityID returns the id at the end of an item's or property's IRI, or "" if
// the IRI is of something else.
func entityID(iri string) string {
	id, found := strings.CutPrefix(iri, entityPrefix)
	if !found {
		return ""
	}
	return id
}
