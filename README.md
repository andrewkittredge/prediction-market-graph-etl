# Prediction market graph ETL

Combines data from the author's [prediction market database](https://app.snowflake.com/marketplace/providers/GZT1Z3TUXVI/Prediction%20Market%20Data), the public SEC XBRL database and WIKIDATA and write it to a neo4j instance.

## Running it

> **Every run deletes the graph.** Use an empty Neo4j. A run that fails partway leaves the graph incomplete; run it again.


Put the Snowflake settings in a `.env` file. The token is a Snowflake programmatic access token, and the role only needs to read the tables.

```
SNOWFLAKE_ACCOUNT=
SNOWFLAKE_WAREHOUSE=
SNOWFLAKE_WEBSITE_USER=
SNOWFLAKE_WEBSITE_TOKEN=
SNOWFLAKE_WEBSITE_ROLE=
```

Then, from this folder:

```
go run . -env .env
```

| Flag | Default | Meaning |
|---|---|---|
| `-env` | `../../.env` | File with the Snowflake settings |
| `-neo4j` | `bolt://127.0.0.1:7687` | Address of Neo4j |
| `-prices` | off | Load the price history too, which is millions of rows |
| `-sec` | off | Replace only the SEC data, the organizations and the documentation of a graph that is already there. Can't be used with `-prices` |

The tests need neither Snowflake nor Neo4j: `go test ./...`

## How it works

```
Snowflake
├─ PREDICTION_MARKET_FACTORS ───────────────(database/sql)────┐
│    events, markets, prices                                  │
└─ SNOWFLAKE_PUBLIC_DATA_FREE ──────────────(database/sql)────┼──> Go ──(Neo4j driver)──> Neo4j
     companies, SEC filings                                   │
Wikidata ───────────────────────────────────(SPARQL)──────────┘
```