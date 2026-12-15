package graph

// The organization each entity is: one row per entity, with the ticker that
// stands for the organization. Entities with the same ticker are the same
// organization, such as Google and Alphabet.
//
// The markets about a few entities carry several tickers, some out of date or
// wrong. The one that counts is the commonest that a company in the SEC's data
// has, or the commonest of all if no company has any. Linking an entity to all of
// them would join organizations that are separate: one of Ares Management's is
// Ares Capital's.
//
// Only NYSE and Nasdaq companies are candidates because exchanges reuse each
// other's tickers ('CCL' is Carnival, Coca-Cola Amatil and P&O).
const entityOrganizationsSQL = `WITH listed_companies AS (
    SELECT DISTINCT
        companies.CIK,
        companies.PRIMARY_TICKER AS TICKER
    FROM ` + companyTable + ` AS companies
    WHERE companies.CIK IS NOT NULL
        AND companies.PRIMARY_TICKER IS NOT NULL
        AND companies.PRIMARY_EXCHANGE_CODE IN ('NAS', 'NYS')
),
entity_tickers AS (
    SELECT
        markets.STD_RESOLVED_ENTITY_ID AS QID,
        markets.STD_RESOLVED_TICKER AS TICKER,
        COUNT(*) AS MARKET_COUNT
    FROM ` + marketsTable + ` AS markets
    WHERE ` + isAboutTicker + `
        AND markets.STD_RESOLVED_TICKER IS NOT NULL
    GROUP BY markets.STD_RESOLVED_ENTITY_ID, markets.STD_RESOLVED_TICKER
),
entity_organizations AS (
    SELECT QID, TICKER
    FROM entity_tickers
    QUALIFY ROW_NUMBER() OVER (
        PARTITION BY QID
        ORDER BY
            IFF(TICKER IN (SELECT TICKER FROM listed_companies), 0, 1),
            MARKET_COUNT DESC,
            TICKER
    ) = 1
)`

// An organization is what an entity and the SEC's company have in common: both
// identify it, and organizationCompanies in sec.go links the companies. It has the
// name of its entity with the most markets.
//
// It comes from every exchange that has a market about one of its entities, and
// from the SEC too if it has a company.
var organizations = Dataset{
	Name: "organizations",
	Query: entityOrganizationsSQL + `,
entity_markets AS (
    SELECT
        markets.STD_RESOLVED_ENTITY_ID AS QID,
        MODE(markets.STD_RESOLVED_ENTITY) AS NAME,
        ARRAY_TO_STRING(ARRAY_UNIQUE_AGG(markets.MARKET), '|') AS EXCHANGES,
        COUNT(*) AS MARKET_COUNT
    FROM ` + marketsTable + ` AS markets
    WHERE ` + isAboutTicker + `
    GROUP BY markets.STD_RESOLVED_ENTITY_ID
)
SELECT
    entity_organizations.QID AS "qid",
    entity_organizations.TICKER AS "ticker",
    FIRST_VALUE(entity_markets.NAME) OVER (
        PARTITION BY entity_organizations.TICKER
        ORDER BY entity_markets.MARKET_COUNT DESC, entity_organizations.QID
    ) AS "name",
    entity_markets.EXCHANGES AS "exchanges"
FROM entity_organizations
INNER JOIN entity_markets
    ON entity_markets.QID = entity_organizations.QID`,
	Cypher: `
UNWIND $rows AS row
MATCH (entity:Entity {qid: row.qid})
MERGE (organization:Organization {ticker: row.ticker})
ON CREATE SET organization.name = row.name
CREATE (entity)-[:IDENTIFIES]->(organization)
WITH entity, organization, row
UNWIND split(row.exchanges, '|') AS exchange
MATCH (source:DataSource {name: exchange})
MERGE (organization)-[:FROM_SOURCE]->(source)
RETURN count(DISTINCT entity) AS handled`,
}
