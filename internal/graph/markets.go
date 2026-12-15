package graph

// The standardized tables the graph is built from.
const (
	// marketsTable is a temporary name: it becomes STANDARDIZED_MARKETS when
	// snowflake/standardized_tables_swap.sql is run.
	marketsTable = "PREDICTION_MARKET_FACTORS.PUBLIC.STANDARDIZED_MARKETS_NEW"
	eventsTable  = "PREDICTION_MARKET_FACTORS.PUBLIC.STANDARDIZED_EVENTS"
	pricesTable  = "PREDICTION_MARKET_FACTORS.PUBLIC.STANDARDIZED_PRICES"
)

// isAboutTicker selects the markets about an entity that has a stock ticker,
// the only entities in the graph. It looks at the entity and not at the
// market's own row, because about one in seven of these markets lacks the
// ticker that others about the same entity carry.
//
// A few rows hold LLM debris where the Wikidata id should be, which the pattern
// (anchored at both ends) keeps out.
const isAboutTicker = `markets.STD_RESOLVED_ENTITY_ID IN (
        SELECT STD_RESOLVED_ENTITY_ID
        FROM ` + marketsTable + `
        WHERE REGEXP_LIKE(STD_RESOLVED_ENTITY_ID, 'Q[0-9]+')
            AND STD_RESOLVED_TICKER IS NOT NULL
    )`

// The markets in the graph: every market of an event that has at least one
// market about an entity with a ticker.
const loadedMarketsSQL = `WITH loaded_events AS (
    SELECT DISTINCT markets.MARKET, markets.EVENT_ID
    FROM ` + marketsTable + ` AS markets
    WHERE ` + isAboutTicker + `
),
loaded_markets AS (
    SELECT markets.*
    FROM ` + marketsTable + ` AS markets
    INNER JOIN loaded_events
        ON loaded_events.MARKET = markets.MARKET
        AND loaded_events.EVENT_ID = markets.EVENT_ID
)`

// An id alone is not a key, because the two exchanges' ids overlap.
const (
	marketKey = "markets.MARKET || ':' || markets.MARKET_ID"
	eventKey  = "markets.MARKET || ':' || markets.EVENT_ID"
)

// Times travel as ISO 8601 text, which datetime() in the Cypher turns into a
// point in time. That leaves only text and numbers to pass between the drivers.
func utcTimestamp(column string) string {
	return "TO_VARCHAR(CONVERT_TIMEZONE('UTC', " + column + `), 'YYYY-MM-DD"T"HH24:MI:SS"Z"')`
}

var events = Dataset{
	Name: "events",
	Query: loadedMarketsSQL + `
SELECT
    events.MARKET || ':' || events.EVENT_ID AS "key",
    events.MARKET AS "exchange",
    events.EVENT_TICKER AS "ticker",
    events.EVENT_TITLE AS "title",
    events.EVENT_CATEGORY AS "category"
FROM ` + eventsTable + ` AS events
INNER JOIN loaded_events
    ON loaded_events.MARKET = events.MARKET
    AND loaded_events.EVENT_ID = events.EVENT_ID`,
	Cypher: `
UNWIND $rows AS row
MERGE (source:DataSource {name: row.exchange})
MERGE (exchange:Exchange {name: row.exchange})
MERGE (exchange)-[:FROM_SOURCE]->(source)
CREATE (event:Event)-[:LISTED_ON]->(exchange)
CREATE (event)-[:FROM_SOURCE]->(source)
SET event = row {.key, .ticker, .title, .category}
RETURN count(*) AS handled`,
}

// The exchange, the event type and the property are nodes that the markets share,
// not properties of each market. A market that isn't standardized has neither an
// event type nor a property; the subqueries then do nothing and keep its row.
//
// An event type or property comes from every exchange that has a market with it,
// so it can have two sources.
var markets = Dataset{
	Name: "markets",
	Query: loadedMarketsSQL + `,
latest AS (
    SELECT prices.*
    FROM ` + pricesTable + ` AS prices
    INNER JOIN loaded_markets
        ON loaded_markets.MARKET = prices.MARKET
        AND loaded_markets.MARKET_ID = prices.MARKET_ID
    QUALIFY ROW_NUMBER() OVER (
        PARTITION BY prices.MARKET, prices.MARKET_ID
        ORDER BY prices.PRICE_TIME DESC, ` + priceTieBreak + `
    ) = 1
)
SELECT
    ` + marketKey + ` AS "key",
    ` + eventKey + ` AS "eventKey",
    markets.MARKET AS "exchange",
    markets.MARKET_TICKER AS "ticker",
    markets.MARKET_TITLE AS "title",
    markets.MARKET_DESCRIPTION AS "description",
    ` + utcTimestamp("markets.MARKET_START") + ` AS "opens",
    ` + utcTimestamp("markets.MARKET_CLOSE") + ` AS "closes",
    ` + utcTimestamp("markets.CLOSED_TIME") + ` AS "closedAt",
    markets.OUTCOME AS "outcome",
    markets.RESOLUTION AS "resolution",
    markets.STD_EVENT_TYPE AS "eventType",
    markets.STD_EVENT AS "eventName",
    markets.STD_PROPERTY AS "property",
    markets.STD_OPERATOR AS "operator",
    markets.STD_PROPERTY_VALUE::VARCHAR AS "propertyValue",
    TRY_TO_DOUBLE(markets.STD_PROPERTY_VALUE::VARCHAR) AS "propertyValueNumber",
    latest.PRICE::FLOAT AS "lastPrice",
    latest.BID AS "lastBid",
    latest.ASK AS "lastAsk",
    latest.VOLUME AS "lastVolume",
    ` + priceTime("latest") + ` AS "lastPriceTime"
FROM loaded_markets AS markets
LEFT JOIN latest
    ON latest.MARKET = markets.MARKET
    AND latest.MARKET_ID = markets.MARKET_ID`,
	Cypher: `
UNWIND $rows AS row
MATCH (source:DataSource {name: row.exchange})
MATCH (exchange:Exchange {name: row.exchange})
MATCH (event:Event {key: row.eventKey})
CREATE (market:Market)-[:IN_EVENT]->(event)
CREATE (market)-[:LISTED_ON]->(exchange)
CREATE (market)-[:FROM_SOURCE]->(source)
SET market = row {
    .key, .ticker, .title, .description, .outcome, .resolution,
    .eventName, .operator, .propertyValue, .propertyValueNumber,
    .lastPrice, .lastBid, .lastAsk, .lastVolume,
    opens: datetime(row.opens),
    closes: datetime(row.closes),
    closedAt: datetime(row.closedAt),
    lastPriceTime: datetime(row.lastPriceTime)
}
CALL (row, market, source) {
    WITH * WHERE row.eventType IS NOT NULL
    MERGE (eventType:EventType {name: row.eventType})
    MERGE (eventType)-[:FROM_SOURCE]->(source)
    CREATE (market)-[:HAS_EVENT_TYPE]->(eventType)
}
CALL (row, market, source) {
    WITH * WHERE row.property IS NOT NULL
    MERGE (property:Property {name: row.property})
    MERGE (property)-[:FROM_SOURCE]->(source)
    CREATE (market)-[:MEASURES]->(property)
}
RETURN count(*) AS handled`,
}

// One node per Wikidata id. A few ids are spelled several ways in the data, or
// carry several tickers: the most common becomes the name or ticker. No name
// contains the "|" that separates them on the way over.
//
// An entity comes from every exchange that has a market about it, so it can have
// two sources here. WikidataDatasets adds Wikidata as another.
var entities = Dataset{
	Name: "entities",
	Query: `SELECT
    markets.STD_RESOLVED_ENTITY_ID AS "qid",
    MODE(markets.STD_RESOLVED_ENTITY) AS "name",
    ARRAY_TO_STRING(ARRAY_UNIQUE_AGG(markets.STD_RESOLVED_ENTITY), '|') AS "names",
    MODE(markets.STD_RESOLVED_TICKER) AS "ticker",
    ARRAY_TO_STRING(ARRAY_UNIQUE_AGG(markets.MARKET), '|') AS "exchanges"
FROM ` + marketsTable + ` AS markets
WHERE ` + isAboutTicker + `
GROUP BY markets.STD_RESOLVED_ENTITY_ID`,
	Cypher: `
UNWIND $rows AS row
CREATE (entity:Entity:Item)
SET entity = row {.qid, .name, .ticker, names: split(row.names, '|')}
WITH row, entity
UNWIND split(row.exchanges, '|') AS exchange
MATCH (source:DataSource {name: exchange})
CREATE (entity)-[:FROM_SOURCE]->(source)
RETURN count(DISTINCT entity) AS handled`,
}

var marketEntities = Dataset{
	Name: "links from markets to entities",
	Query: `SELECT
    ` + marketKey + ` AS "marketKey",
    markets.STD_RESOLVED_ENTITY_ID AS "qid"
FROM ` + marketsTable + ` AS markets
WHERE ` + isAboutTicker,
	Cypher: `
UNWIND $rows AS row
MATCH (market:Market {key: row.marketKey})
MATCH (entity:Entity {qid: row.qid})
CREATE (market)-[:ABOUT]->(entity)
RETURN count(*) AS handled`,
}
