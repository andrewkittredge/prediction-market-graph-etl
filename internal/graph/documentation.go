package graph

// Neo4j has no descriptions for labels, relationship types and properties, so the
// graph carries its own: a Documentation node for each. They link to each other, as a
// map of the graph, and not to the nodes they describe: that would put any two nodes
// with the same label two steps apart.

// nodeDoc describes a label and the properties of the nodes that have it.
type nodeDoc struct {
	label       string
	description string
	properties  []propertyDoc
}

// propertyDoc describes a property of a node.
type propertyDoc struct {
	name        string
	description string
}

// relationshipDoc describes a relationship type and the labels of its two ends.
type relationshipDoc struct {
	name        string
	from, to    []string
	description string
}

var nodeDocs = []nodeDoc{
	{"DataSource", "Where nodes come from. Every node but this one and Documentation links to at least one with FROM_SOURCE.", []propertyDoc{
		{"name", "'kalshi', 'polymarket', 'Wikidata' or 'Securities and Exchange Commission'."},
	}},
	{"Exchange", "A prediction market exchange.", []propertyDoc{
		{"name", "'kalshi' or 'polymarket'."},
	}},
	{"Event", "What an exchange groups related markets under, such as one earnings call or one share price on one date. Only events with at least one market about an Entity are in the graph, with all of their markets.", []propertyDoc{
		{"key", "'<exchange>:<id>'. The id alone is not unique."},
		{"ticker", "The exchange's own code for the event, not a stock ticker."},
		{"title", "The exchange's title."},
		{"category", "In lower case: sports, politics, crypto, ..."},
	}},
	{"Market", "One contract that pays out if its outcome happens, so its price is roughly that outcome's probability.", []propertyDoc{
		{"key", "'<exchange>:<id>'. The id alone is not unique."},
		{"ticker", "The exchange's own code for the market, not a stock ticker."},
		{"title", "The question, as the exchange words it."},
		{"description", "The resolution rules. Long."},
		{"opens", "When trading is scheduled to start, in UTC."},
		{"closes", "When trading is scheduled to end, in UTC."},
		{"closedAt", "When the market actually closed, in UTC."},
		{"outcome", "The outcome the price is the price of."},
		{"resolution", "The outcome that won. An open market has none on Polymarket and an empty one on Kalshi: test for it with coalesce(market.resolution, \"\") = \"\"."},
		{"eventName", "The named occurrence the market is about, such as 'Q3 earnings call'."},
		{"operator", "How the measured Property is compared with propertyValue: greater_than, equal, between, contains, ..."},
		{"propertyValue", "The threshold, as text. A range is a JSON array."},
		{"propertyValueNumber", "The threshold as a number, when it is a single one."},
		{"lastPrice", "The latest price, from 0 to 1. Absent if the market did not trade on the latest day there is data for."},
		{"lastBid", "The latest bid."},
		{"lastAsk", "The latest ask."},
		{"lastVolume", "The volume of the latest observation."},
		{"lastPriceTime", "When lastPrice, lastBid, lastAsk and lastVolume were observed, in UTC."},
	}},
	{"EventType", "The kind of question a market asks.", []propertyDoc{
		{"name", "'share price', 'corporate KPI', 'valuation', ..."},
	}},
	{"Property", "What a market measures about its entity.", []propertyDoc{
		{"name", "'close', 'say', 'market cap', ..."},
	}},
	{"Entity", "Something with a stock ticker that markets are about, identified by its Wikidata item. Mostly companies, and a few indices. Every Entity is also an Item.", []propertyDoc{
		{"qid", "The Wikidata id, such as 'Q2283' for Microsoft."},
		{"name", "The commonest spelling in the market data."},
		{"names", "Every spelling in the market data."},
		{"ticker", "The commonest stock ticker in the market data."},
		{"description", "Wikidata's one line about it."},
		{"inceptionYear", "The year it was founded, from Wikidata."},
	}},
	{"Item", "Anything in Wikidata: a person, an industry, a country, a company. Those that are not an Entity are here because a Wikidata statement about an Entity leads to them.", []propertyDoc{
		{"qid", "The Wikidata id."},
		{"name", "The English name, if Wikidata has one."},
	}},
	{"Organization", "The real-world organization that an Entity and a Company both identify, matched on the ticker. Entities with the same ticker, such as Google and Alphabet, share one. Indices have one too, because nothing in the data tells them apart.", []propertyDoc{
		{"ticker", "The stock ticker. Unique. It can differ from the ticker of an Entity whose markets carry several."},
		{"name", "The name of its Entity with the most markets."},
	}},
	{"PriceObservation", "The price of a market at one time. Only markets about an Entity have them, and only if the graph was loaded with the price history.", []propertyDoc{
		{"time", "When it was observed, in UTC."},
		{"price", "From 0 to 1. Absent on days a Kalshi market did not trade, which is most of its days."},
		{"bid", "The bid."},
		{"ask", "The ask."},
		{"volume", "The volume."},
	}},
	{"Company", "A company as the SEC knows it, listed on NYSE or Nasdaq.", []propertyDoc{
		{"cik", "The SEC's id for it: ten digits, with leading zeros."},
		{"name", "The name in the SEC data."},
		{"ticker", "Its primary stock ticker."},
		{"stockExchange", "'NYS' for NYSE or 'NAS' for Nasdaq."},
	}},
	{"Filing", "A document a company filed with the SEC.", []propertyDoc{
		{"key", "'<cik>:<accession number>'."},
		{"accessionNumber", "The SEC's id for the filing."},
		{"form", "The type of filing: '10-K' for a year, '10-Q' for a quarter, ..."},
	}},
	{"Fact", "One figure stated in a filing, always the company's total and not a segment's. Only a filing's most recent figures are loaded, not the earlier ones it repeats for comparison.", []propertyDoc{
		{"concept", "Assets, Liabilities, Revenue or NetIncome."},
		{"tag", "The XBRL tag it was reported under. Revenue has several, which can differ for the same period."},
		{"measure", "The filing's own wording for it."},
		{"value", "The figure, in the unit."},
		{"unit", "What the value is in, such as USD."},
		{"periodStart", "The first day it covers. Absent for a balance sheet figure."},
		{"periodEnd", "The last day it covers, or the date of the balance sheet."},
		{"coveredQuarters", "How many quarters it covers: 0 for a point in time, 1 for a quarter, 4 for a year. Tells a quarter from the year to date."},
	}},
	{"Period", "A fiscal period of one company.", []propertyDoc{
		{"key", "'<cik>:<fiscal year>:<fiscal period>', or '<cik>:<end date>' if the fiscal calendar lacks it."},
		{"fiscalYear", "The company's own fiscal year: Nvidia's 2027 ends in January 2027. Absent if the fiscal calendar lacks the period."},
		{"fiscalPeriod", "'Q1' to 'Q4', or 'FY' for the year's totals and its closing balance sheet. Absent if the fiscal calendar lacks the period."},
		{"endDate", "The last day of the period."},
	}},
	{"Documentation", "Describes a label, relationship type or property of this graph. Links only to other Documentation nodes.", []propertyDoc{
		{"kind", "'node', 'relationship' or 'property'."},
		{"name", "The label, relationship type or property it describes."},
		{"on", "For a property, the label of the nodes that have it."},
		{"from", "For a relationship, the labels it can start at."},
		{"to", "For a relationship, the labels it can end at."},
		{"description", "What it means."},
	}},
}

var relationshipDocs = []relationshipDoc{
	{"LISTED_ON", []string{"Event", "Market"}, []string{"Exchange"}, "The exchange it trades on."},
	{"IN_EVENT", []string{"Market"}, []string{"Event"}, "The event the market belongs to."},
	{"HAS_EVENT_TYPE", []string{"Market"}, []string{"EventType"}, "The kind of question the market asks. Absent if the market could not be standardized."},
	{"MEASURES", []string{"Market"}, []string{"Property"}, "What the market measures. Its operator and propertyValue say what that is compared with. Absent if the market could not be standardized."},
	{"ABOUT", []string{"Market"}, []string{"Entity"}, "Who or what the market is about. Absent for about one market in ten, which is unresolved or about something without a ticker."},
	{"IDENTIFIES", []string{"Entity", "Company"}, []string{"Organization"}, "The organization this is a record of. Go through it to get from an Entity to its Company."},
	{"PRICE_OF", []string{"PriceObservation"}, []string{"Market"}, "The market whose price was observed."},
	{"FILED", []string{"Company"}, []string{"Filing"}, "A filing the company made with the SEC."},
	{"STATES", []string{"Filing"}, []string{"Fact"}, "A figure in the filing."},
	{"FOR_PERIOD", []string{"Fact"}, []string{"Period"}, "The fiscal period the figure is for. A quarter's figure and the year to date's share one; coveredQuarters tells them apart."},
	{"FROM_SOURCE", []string{
		"Exchange", "Event", "Market", "EventType", "Property", "Entity", "Item",
		"Organization", "PriceObservation", "Company", "Filing", "Fact", "Period",
	}, []string{"DataSource"}, "Where the node comes from. An Entity, EventType, Property or Organization can have several."},
	{"INSTANCE_OF", []string{"Entity"}, []string{"Item"}, "What kind of thing it is (Wikidata P31)."},
	{"COUNTRY", []string{"Entity"}, []string{"Item"}, "Its country (Wikidata P17)."},
	{"HEADQUARTERS", []string{"Entity"}, []string{"Item"}, "Where its headquarters are (Wikidata P159)."},
	{"CEO", []string{"Entity"}, []string{"Item"}, "Its chief executive (Wikidata P169). There can be several, some out of date."},
	{"INDUSTRY", []string{"Entity"}, []string{"Item"}, "An industry it is in (Wikidata P452)."},
	{"FOUNDED_BY", []string{"Entity"}, []string{"Item"}, "A founder (Wikidata P112)."},
	{"OWNED_BY", []string{"Entity"}, []string{"Item"}, "An owner (Wikidata P127), including shareholders with a small stake."},
	{"SUBSIDIARY", []string{"Entity"}, []string{"Item"}, "A company it owns (Wikidata P355)."},
	{"BOARD_MEMBER", []string{"Entity"}, []string{"Item"}, "A member of its board (Wikidata P3320)."},
	{"PRODUCES", []string{"Entity"}, []string{"Item"}, "A product or service of its (Wikidata P1056)."},
	{"HAS_PROPERTY", []string{"Documentation"}, []string{"Documentation"}, "From the description of a label to that of a property its nodes have. Not to be confused with the Property nodes, which are what markets measure."},
	{"STARTS_AT", []string{"Documentation"}, []string{"Documentation"}, "From the description of a relationship type to that of a label it can start at."},
	{"ENDS_AT", []string{"Documentation"}, []string{"Documentation"}, "From the description of a relationship type to that of a label it can end at."},
}

var documentation = Dataset{
	Name: "documentation",
	Rows: documentationRows(),
	Cypher: `
UNWIND $rows AS row
CREATE (doc:Documentation)
SET doc = row
RETURN count(*) AS handled`,
}

// The datasets below link the Documentation nodes, so they go after documentation.

var documentationProperties = Dataset{
	Name: "documentation of properties",
	Rows: documentationPropertyRows(),
	Cypher: `
UNWIND $rows AS row
MATCH (label:Documentation {kind: 'node', name: row.label})
MATCH (property:Documentation {kind: 'property', on: row.label, name: row.property})
CREATE (label)-[:HAS_PROPERTY]->(property)
RETURN count(*) AS handled`,
}

var documentationStarts = Dataset{
	Name: "documentation of relationship starts",
	Rows: documentationEndRows(func(doc relationshipDoc) []string { return doc.from }),
	Cypher: `
UNWIND $rows AS row
MATCH (relationship:Documentation {kind: 'relationship', name: row.relationship})
MATCH (label:Documentation {kind: 'node', name: row.label})
CREATE (relationship)-[:STARTS_AT]->(label)
RETURN count(*) AS handled`,
}

var documentationEnds = Dataset{
	Name: "documentation of relationship ends",
	Rows: documentationEndRows(func(doc relationshipDoc) []string { return doc.to }),
	Cypher: `
UNWIND $rows AS row
MATCH (relationship:Documentation {kind: 'relationship', name: row.relationship})
MATCH (label:Documentation {kind: 'node', name: row.label})
CREATE (relationship)-[:ENDS_AT]->(label)
RETURN count(*) AS handled`,
}

// documentationRows returns the properties of every Documentation node.
func documentationRows() []map[string]any {
	var rows []map[string]any
	for _, node := range nodeDocs {
		rows = append(rows, map[string]any{
			"kind": "node", "name": node.label, "description": node.description,
		})
		for _, property := range node.properties {
			rows = append(rows, map[string]any{
				"kind": "property", "on": node.label, "name": property.name, "description": property.description,
			})
		}
	}
	for _, relationship := range relationshipDocs {
		rows = append(rows, map[string]any{
			"kind": "relationship", "name": relationship.name,
			"from": relationship.from, "to": relationship.to, "description": relationship.description,
		})
	}
	return rows
}

// documentationPropertyRows returns each label with each of its properties.
func documentationPropertyRows() []map[string]any {
	var rows []map[string]any
	for _, node := range nodeDocs {
		for _, property := range node.properties {
			rows = append(rows, map[string]any{"label": node.label, "property": property.name})
		}
	}
	return rows
}

// documentationEndRows returns each relationship type with each of the labels that
// labels returns for it.
func documentationEndRows(labels func(relationshipDoc) []string) []map[string]any {
	var rows []map[string]any
	for _, relationship := range relationshipDocs {
		for _, label := range labels(relationship) {
			rows = append(rows, map[string]any{"relationship": relationship.name, "label": label})
		}
	}
	return rows
}
