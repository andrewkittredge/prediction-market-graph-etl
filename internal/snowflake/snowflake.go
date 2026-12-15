// Package snowflake opens the connection the graph's data is read over, and reads
// small results from it.
package snowflake

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"github.com/snowflakedb/gosnowflake/v2"
)

// Open returns a database that connects as the read-only website user, whose role
// can read both the dataset and the SEC tables. It takes the settings from the
// environment and doesn't connect yet. No database or schema is set, so queries
// have to name their tables in full.
func Open() (*sql.DB, error) {
	config := gosnowflake.Config{
		Authenticator: gosnowflake.AuthTypePat,
		Application:   "graph_db_etl",
	}
	for _, setting := range []struct {
		name  string
		field *string
	}{
		{"SNOWFLAKE_ACCOUNT", &config.Account},
		{"SNOWFLAKE_WAREHOUSE", &config.Warehouse},
		{"SNOWFLAKE_WEBSITE_USER", &config.User},
		{"SNOWFLAKE_WEBSITE_TOKEN", &config.Token},
		{"SNOWFLAKE_WEBSITE_ROLE", &config.Role},
	} {
		*setting.field = os.Getenv(setting.name)
		if *setting.field == "" {
			return nil, fmt.Errorf("%s is not set", setting.name)
		}
	}
	return sql.OpenDB(gosnowflake.NewConnector(gosnowflake.SnowflakeDriver{}, config)), nil
}

// Strings runs a query that selects one text column and returns its values.
func Strings(ctx context.Context, db *sql.DB, query string) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}
