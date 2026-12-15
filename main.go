// Command etl builds the prediction market graph: it reads from Snowflake and
// Wikidata and writes to a running Neo4j, replacing whatever graph is there, or
// with -sec only the SEC's part of it, the organizations and the documentation.
// Run it from its own folder:
//
//	go run .          # everything but the price history
//	go run . -prices  # with the price history, which is millions of rows
//	go run . -sec     # only the organizations, companies, filings, facts, periods and documentation
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/joho/godotenv"
	"github.com/neo4j/neo4j-go-driver/v6/neo4j"

	"github.com/andrewkittredge/prediction-market-graph-etl/internal/graph"
	"github.com/andrewkittredge/prediction-market-graph-etl/internal/load"
	"github.com/andrewkittredge/prediction-market-graph-etl/internal/snowflake"
	"github.com/andrewkittredge/prediction-market-graph-etl/internal/wikidata"
)

// main parses the flags and runs the load.
func main() {
	envFile := flag.String("env", "../../.env", "file with the Snowflake credentials")
	uri := flag.String("neo4j", "bolt://127.0.0.1:7687", "address of Neo4j")
	withPrices := flag.Bool("prices", false, "load the price history too")
	onlySEC := flag.Bool("sec", false, "replace only the SEC nodes, the organizations and the documentation of the graph that is there")
	flag.Parse()
	if *onlySEC && *withPrices {
		log.Fatal("-sec and -prices can't be used together")
	}

	if err := run(context.Background(), *envFile, *uri, *withPrices, *onlySEC); err != nil {
		log.Fatal(err)
	}
	log.Printf("done; the graph is in the Neo4j at %s", *uri)
}

// run replaces the graph in the Neo4j at uri with one built from Snowflake, whose
// credentials it reads from envFile, and Wikidata. The price history is included
// only if withPrices is set. With onlySEC, just the SEC nodes, the
// organizations and the documentation are replaced, and Wikidata is not queried.
// The old nodes are deleted before the new ones are loaded, so a run that fails
// partway leaves an incomplete graph; running again fixes it.
func run(ctx context.Context, envFile, uri string, withPrices, onlySEC bool) error {
	if err := godotenv.Load(envFile); err != nil {
		return fmt.Errorf("loading %s: %w", envFile, err)
	}
	from, err := snowflake.Open()
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := neo4j.NewDriver(uri, neo4j.NoAuth())
	if err != nil {
		return err
	}
	defer to.Close(ctx)

	part := graph.Whole(withPrices)
	if onlySEC {
		part = graph.SEC()
	} else {
		fromWikidata, err := wikidata.Fetch(ctx, from)
		if err != nil {
			return err
		}
		part.Datasets = append(part.Datasets, fromWikidata...)
	}
	log.Printf("deleting the %s that is there", part.Name)
	if err := load.RunStatements(ctx, to, part.Deletes); err != nil {
		return err
	}
	if err := load.RunStatements(ctx, to, graph.Schema); err != nil {
		return err
	}
	return load.Datasets(ctx, from, to, part.Datasets)
}
