package graph

// EntityIDsQuery selects the Wikidata ids of the entities in the graph.
const EntityIDsQuery = `SELECT DISTINCT markets.STD_RESOLVED_ENTITY_ID
FROM ` + marketsTable + ` AS markets
WHERE ` + isAboutTicker

// WikidataRelationships maps the Wikidata properties in the graph to the type of
// relationship each becomes. The values of all of them are items.
//
// "Owner of" (P1830) is left out: its hundreds of values per company are mostly
// buildings and the like, and owned-by has the companies among them.
var WikidataRelationships = map[string]string{
	"P31":   "INSTANCE_OF",
	"P17":   "COUNTRY",
	"P159":  "HEADQUARTERS",
	"P169":  "CEO",
	"P452":  "INDUSTRY",
	"P112":  "FOUNDED_BY",
	"P127":  "OWNED_BY",
	"P355":  "SUBSIDIARY",
	"P3320": "BOARD_MEMBER",
	"P1056": "PRODUCES",
}

// WikidataDatasets returns the datasets that add to the entities what Wikidata says
// about them. They go after those of Whole, which create the entities. The rows of
// summaries have the fields qid, description and inceptionYear, and those of
// statements qid, relationship, valueQid and valueName.
func WikidataDatasets(summaries, statements []map[string]any) []Dataset {
	return []Dataset{
		{Name: "Wikidata summaries", Rows: summaries, Cypher: summariesCypher},
		{Name: "Wikidata statements", Rows: statements, Cypher: statementsCypher},
	}
}

const summariesCypher = `
UNWIND $rows AS row
MATCH (entity:Entity {qid: row.qid})
MERGE (source:DataSource {name: 'Wikidata'})
MERGE (entity)-[:FROM_SOURCE]->(source)
SET entity.description = row.description, entity.inceptionYear = row.inceptionYear
RETURN count(*) AS handled`

// The value of a statement may be an entity itself, which then keeps its name.
const statementsCypher = `
UNWIND $rows AS row
MATCH (entity:Entity {qid: row.qid})
MERGE (source:DataSource {name: 'Wikidata'})
MERGE (entity)-[:FROM_SOURCE]->(source)
MERGE (item:Item {qid: row.valueQid})
ON CREATE SET item.name = row.valueName
MERGE (item)-[:FROM_SOURCE]->(source)
MERGE (entity)-[:$(row.relationship)]->(item)
RETURN count(*) AS handled`
