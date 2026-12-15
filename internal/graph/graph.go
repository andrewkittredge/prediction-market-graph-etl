// Package graph defines what is in the prediction market graph: the Snowflake
// queries and Wikidata properties its nodes and relationships come from, and the
// Cypher that creates them.
package graph

// Dataset is a set of rows, from Snowflake or elsewhere, and what becomes of them
// in Neo4j.
type Dataset struct {
	// Name is what the dataset is called in the log.
	Name string
	// Query is the SQL. Its column names are the fields of the rows that Cypher
	// sees, so they are quoted to keep their case.
	Query string
	// Rows are the rows themselves, for a dataset that is not from Snowflake. If
	// they are not nil, Query is not used.
	Rows []map[string]any
	// Cypher creates the nodes and relationships for the batch of rows in $rows.
	// It returns how many rows it handled: a MATCH that finds nothing drops its
	// row without an error, and the count is what gives that away.
	Cypher string
}

// Schema holds the statements that create the constraints and indexes. Each is
// safe to repeat. A constraint is also an index on its property, which the
// MATCH clauses of the datasets depend on.
var Schema = []string{
	"CREATE CONSTRAINT data_source_name IF NOT EXISTS FOR (n:DataSource) REQUIRE n.name IS UNIQUE",
	"CREATE CONSTRAINT exchange_name IF NOT EXISTS FOR (n:Exchange) REQUIRE n.name IS UNIQUE",
	"CREATE CONSTRAINT event_key IF NOT EXISTS FOR (n:Event) REQUIRE n.key IS UNIQUE",
	"CREATE CONSTRAINT market_key IF NOT EXISTS FOR (n:Market) REQUIRE n.key IS UNIQUE",
	"CREATE CONSTRAINT event_type_name IF NOT EXISTS FOR (n:EventType) REQUIRE n.name IS UNIQUE",
	"CREATE CONSTRAINT property_name IF NOT EXISTS FOR (n:Property) REQUIRE n.name IS UNIQUE",
	"CREATE CONSTRAINT entity_qid IF NOT EXISTS FOR (n:Entity) REQUIRE n.qid IS UNIQUE",
	"CREATE CONSTRAINT item_qid IF NOT EXISTS FOR (n:Item) REQUIRE n.qid IS UNIQUE",
	"CREATE CONSTRAINT organization_ticker IF NOT EXISTS FOR (n:Organization) REQUIRE n.ticker IS UNIQUE",
	"CREATE CONSTRAINT company_cik IF NOT EXISTS FOR (n:Company) REQUIRE n.cik IS UNIQUE",
	"CREATE CONSTRAINT filing_key IF NOT EXISTS FOR (n:Filing) REQUIRE n.key IS UNIQUE",
	"CREATE CONSTRAINT period_key IF NOT EXISTS FOR (n:Period) REQUIRE n.key IS UNIQUE",
	"CREATE INDEX entity_name IF NOT EXISTS FOR (n:Entity) ON (n.name)",
	"CREATE INDEX item_name IF NOT EXISTS FOR (n:Item) ON (n.name)",
	"CREATE INDEX entity_ticker IF NOT EXISTS FOR (n:Entity) ON (n.ticker)",
	"CREATE INDEX company_ticker IF NOT EXISTS FOR (n:Company) ON (n.ticker)",
	"CREATE INDEX market_closes IF NOT EXISTS FOR (n:Market) ON (n.closes)",
	"CREATE INDEX fact_concept IF NOT EXISTS FOR (n:Fact) ON (n.concept)",
	"CALL db.awaitIndexes(600)",
}

// Every node but the DataSource nodes themselves and the Documentation has a FROM_SOURCE relationship
// to the DataSource it came from. Those of the exchanges are named as in the
// MARKET column, 'kalshi' and 'polymarket', and are created with the events; the
// SEC's is 'Securities and Exchange Commission', created with the companies; and
// 'Wikidata' is created with what Wikidata says about the entities.

// Part is a part of the graph that can be replaced by itself: the statements that
// delete its nodes, and the datasets that create them again.
type Part struct {
	// Name is what the part is called in the log.
	Name string
	// Deletes holds the statements that delete the part's nodes, with their
	// relationships. They run outside a transaction: a part may not fit in memory,
	// so it is deleted in batches, with CALL IN TRANSACTIONS.
	Deletes []string
	// Datasets are in an order in which every node exists before something links
	// to it.
	Datasets []Dataset
}

// Whole returns the part that is the whole graph, with every dataset but those from
// Wikidata: those of WikidataDatasets go after them. The price history is by far the
// largest dataset, so it is only included when asked for.
func Whole(withPrices bool) Part {
	datasets := []Dataset{events, markets, entities, marketEntities}
	datasets = append(datasets, SEC().Datasets...)
	if withPrices {
		datasets = append(datasets, prices)
	}
	return Part{
		Name: "graph",
		// The data sources go last: every other node links to one, and deleting a
		// node deletes all its relationships in the same transaction.
		Deletes: []string{
			"MATCH (n) WHERE NOT n:DataSource CALL (n) { DETACH DELETE n } IN TRANSACTIONS OF 10000 ROWS",
			"MATCH (n:DataSource) DETACH DELETE n",
		},
		Datasets: datasets,
	}
}

// SEC returns the part that comes from the SEC, with the organizations that connect
// its companies to the entities, and the documentation. The entities have to be in
// the graph already. The SEC's DataSource node is not deleted with the rest, because
// the datasets reuse it.
func SEC() Part {
	return Part{
		Name: "SEC part of the graph, with the organizations and the documentation,",
		Deletes: []string{
			"MATCH (n:Documentation|Organization|Company|Filing|Fact|Period) CALL (n) { DETACH DELETE n } IN TRANSACTIONS OF 10000 ROWS",
		},
		Datasets: []Dataset{
			documentation, documentationProperties, documentationStarts, documentationEnds,
			organizations, companies, organizationCompanies, facts,
		},
	}
}
