package graph

// A few thousand Kalshi price rows occur twice, and a couple of dozen of those
// differ in price or volume. One is kept, always the same one.
const priceTieBreak = "prices.VOLUME DESC NULLS LAST, prices.PRICE DESC"

// PRICE_TIME is UTC with no zone, so it only needs the zone written out.
func priceTime(table string) string {
	return "TO_VARCHAR(" + table + `.PRICE_TIME, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')`
}

// The full price history of the markets about an entity with a ticker.
var prices = Dataset{
	Name: "prices",
	Query: `SELECT
    ` + marketKey + ` AS "marketKey",
    markets.MARKET AS "exchange",
    ` + priceTime("prices") + ` AS "time",
    prices.PRICE::FLOAT AS "price",
    prices.BID AS "bid",
    prices.ASK AS "ask",
    prices.VOLUME AS "volume"
FROM ` + pricesTable + ` AS prices
INNER JOIN ` + marketsTable + ` AS markets
    ON markets.MARKET = prices.MARKET
    AND markets.MARKET_ID = prices.MARKET_ID
WHERE ` + isAboutTicker + `
QUALIFY ROW_NUMBER() OVER (
    PARTITION BY prices.MARKET, prices.MARKET_ID, prices.PRICE_TIME
    ORDER BY ` + priceTieBreak + `
) = 1`,
	Cypher: `
UNWIND $rows AS row
MATCH (source:DataSource {name: row.exchange})
MATCH (market:Market {key: row.marketKey})
CREATE (observation:PriceObservation)-[:PRICE_OF]->(market)
CREATE (observation)-[:FROM_SOURCE]->(source)
SET observation = row {.price, .bid, .ask, .volume, time: datetime(row.time)}
RETURN count(*) AS handled`,
}
