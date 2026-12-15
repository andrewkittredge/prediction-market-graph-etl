package load

import (
	"context"
	"fmt"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
)

// RunStatements runs each Cypher statement by itself, in order, and stops at the
// first failure. It uses Session.Run and not a managed transaction, because
// statements with CALL IN TRANSACTIONS are only allowed outside one.
func RunStatements(ctx context.Context, to neo4j.Driver, statements []string) error {
	session := to.NewSession(ctx, neo4j.SessionConfig{DatabaseName: database})
	defer session.Close(ctx)
	for _, statement := range statements {
		result, err := session.Run(ctx, statement, nil)
		if err != nil {
			return fmt.Errorf("%s: %w", statement, err)
		}
		if _, err := result.Consume(ctx); err != nil {
			return fmt.Errorf("%s: %w", statement, err)
		}
	}
	return nil
}
