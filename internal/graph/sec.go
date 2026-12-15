package graph

const (
	companyTable  = "SNOWFLAKE_PUBLIC_DATA_FREE.PUBLIC_DATA_FREE.COMPANY_INDEX"
	calendarTable = "SNOWFLAKE_PUBLIC_DATA_FREE.PUBLIC_DATA_FREE.SEC_FISCAL_CALENDARS"
	secTable      = "SNOWFLAKE_PUBLIC_DATA_FREE.PUBLIC_DATA_FREE.SEC_CORPORATE_REPORT_ATTRIBUTES"
)

// The companies in the graph: those with the ticker of an organization.
const organizationCompaniesSQL = entityOrganizationsSQL + `,
organization_companies AS (
    SELECT CIK, TICKER
    FROM listed_companies
    WHERE TICKER IN (SELECT TICKER FROM entity_organizations)
)`

// The figures in the graph. Revenue has no single tag: companies use different
// ones, and changed them with the 2018 revenue accounting standard.
// A row without METADATA has no XBRL dimensions, which makes it the company's
// total and not one segment's share.
const companyFactsSQL = organizationCompaniesSQL + `,
facts AS (
    SELECT
        reports.*,
        CASE reports.TAG
            WHEN 'Assets' THEN 'Assets'
            WHEN 'Liabilities' THEN 'Liabilities'
            WHEN 'NetIncomeLoss' THEN 'NetIncome'
            ELSE 'Revenue'
        END AS CONCEPT,
        reports.CIK || ':' || reports.ADSH AS FILING_KEY
    FROM ` + secTable + ` AS reports
    WHERE reports.CIK IN (SELECT CIK FROM organization_companies)
        AND reports.TAG IN (
            'Assets',
            'Liabilities',
            'NetIncomeLoss',
            'Revenues',
            'RevenueFromContractWithCustomerExcludingAssessedTax',
            'RevenueFromContractWithCustomerIncludingAssessedTax',
            'SalesRevenueNet',
            'SalesRevenueGoodsNet',
            'RevenuesNetOfInterestExpense'
        )
        AND reports.METADATA IS NULL
        AND TRY_TO_DOUBLE(reports.VALUE) IS NOT NULL
),
-- A filing repeats earlier periods for comparison. Only the figures up to its
-- latest date are its own news: in a 10-Q, the quarter and the year to date.
latest_facts AS (
    SELECT *
    FROM facts
    QUALIFY PERIOD_END_DATE = MAX(PERIOD_END_DATE) OVER (PARTITION BY FILING_KEY)
),
-- The calendar calls the end of the year Q4, or FY for a company that reports
-- only yearly. Here it is Q4 for a figure of that one quarter and FY for the
-- rest: the year's totals, and the balance sheet at its end.
fiscal_facts AS (
    SELECT
        latest_facts.*,
        calendars.FISCAL_YEAR::INTEGER::VARCHAR AS FISCAL_YEAR,
        CASE
            WHEN calendars.FISCAL_PERIOD NOT IN ('Q4', 'FY') THEN calendars.FISCAL_PERIOD
            WHEN calendars.FISCAL_PERIOD IS NOT NULL
                THEN IFF(latest_facts.COVERED_QTRS = 1, 'Q4', 'FY')
        END AS FISCAL_PERIOD
    FROM latest_facts
    LEFT JOIN ` + calendarTable + ` AS calendars
        ON calendars.CIK = latest_facts.CIK
        AND calendars.PERIOD_END_DATE = latest_facts.PERIOD_END_DATE
)`

var companies = Dataset{
	Name: "companies",
	Query: organizationCompaniesSQL + `
SELECT
    companies.CIK AS "cik",
    companies.COMPANY_NAME AS "name",
    companies.PRIMARY_TICKER AS "ticker",
    companies.PRIMARY_EXCHANGE_CODE AS "stockExchange"
FROM ` + companyTable + ` AS companies
WHERE companies.CIK IN (SELECT CIK FROM organization_companies)
    AND companies.PRIMARY_EXCHANGE_CODE IN ('NAS', 'NYS')
QUALIFY ROW_NUMBER() OVER (
    PARTITION BY companies.CIK ORDER BY companies.COMPANY_ID
) = 1`,
	Cypher: `
UNWIND $rows AS row
MERGE (source:DataSource {name: 'Securities and Exchange Commission'})
CREATE (company:Company)-[:FROM_SOURCE]->(source)
SET company = row {.cik, .name, .ticker, .stockExchange}
RETURN count(*) AS handled`,
}

// The other half of the connection from an entity to its company: organizations
// creates the organizations, and this links the companies to them.
var organizationCompanies = Dataset{
	Name: "links from companies to organizations",
	Query: organizationCompaniesSQL + `
SELECT CIK AS "cik", TICKER AS "ticker"
FROM organization_companies`,
	Cypher: `
UNWIND $rows AS row
MATCH (source:DataSource {name: 'Securities and Exchange Commission'})
MATCH (company:Company {cik: row.cik})
MATCH (organization:Organization {ticker: row.ticker})
CREATE (company)-[:IDENTIFIES]->(organization)
MERGE (organization)-[:FROM_SOURCE]->(source)
RETURN count(*) AS handled`,
}

// The latest facts of each filing, the filings and the fiscal periods, together
// because the query scans a table of 620 million rows.
//
// A period belongs to one company, since fiscal years differ. The calendar lacks
// some, many of them before 2011; those are known by their end date alone.
//
// A filing can hold one fact twice, usually with only the wording of its
// description changed. One is kept, always the same one. VARIABLE is the
// provider's id for tag, unit and period length.
var facts = Dataset{
	Name: "filings, facts and periods",
	Query: companyFactsSQL + `
SELECT
    FILING_KEY AS "filingKey",
    CIK AS "cik",
    ADSH AS "accessionNumber",
    MAX(FORM_TYPE) OVER (PARTITION BY FILING_KEY) AS "form",
    CONCEPT AS "concept",
    TAG AS "tag",
    MEASURE_DESCRIPTION AS "measure",
    TRY_TO_DOUBLE(VALUE) AS "value",
    UNIT AS "unit",
    TO_VARCHAR(PERIOD_START_DATE, 'YYYY-MM-DD') AS "periodStart",
    TO_VARCHAR(PERIOD_END_DATE, 'YYYY-MM-DD') AS "periodEnd",
    COVERED_QTRS::VARCHAR AS "coveredQuarters",
    CIK || ':' || COALESCE(
        FISCAL_YEAR || ':' || FISCAL_PERIOD,
        TO_VARCHAR(PERIOD_END_DATE, 'YYYY-MM-DD')
    ) AS "periodKey",
    FISCAL_YEAR AS "fiscalYear",
    FISCAL_PERIOD AS "fiscalPeriod"
FROM fiscal_facts
QUALIFY ROW_NUMBER() OVER (
    PARTITION BY FILING_KEY, VARIABLE, PERIOD_END_DATE
    ORDER BY MEASURE_DESCRIPTION, VALUE
) = 1`,
	Cypher: `
UNWIND $rows AS row
MATCH (source:DataSource {name: 'Securities and Exchange Commission'})
MATCH (company:Company {cik: row.cik})
MERGE (filing:Filing {key: row.filingKey})
ON CREATE SET
    filing.accessionNumber = row.accessionNumber,
    filing.form = row.form
MERGE (company)-[:FILED]->(filing)
MERGE (filing)-[:FROM_SOURCE]->(source)
MERGE (period:Period {key: row.periodKey})
ON CREATE SET
    period.fiscalYear = toInteger(row.fiscalYear),
    period.fiscalPeriod = row.fiscalPeriod,
    period.endDate = date(row.periodEnd)
MERGE (period)-[:FROM_SOURCE]->(source)
CREATE (filing)-[:STATES]->(fact:Fact)-[:FOR_PERIOD]->(period)
CREATE (fact)-[:FROM_SOURCE]->(source)
SET fact = row {
    .concept, .tag, .measure, .value, .unit,
    periodStart: date(row.periodStart),
    periodEnd: date(row.periodEnd),
    coveredQuarters: toInteger(row.coveredQuarters)
}
RETURN count(*) AS handled`,
}
