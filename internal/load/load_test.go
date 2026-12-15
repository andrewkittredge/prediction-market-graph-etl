package load

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/andrewkittredge/prediction-market-graph-etl/internal/graph"
)

// fakeSnowflake answers every query with count numbered rows, then with err.
type fakeSnowflake struct {
	count int
	err   error
}

func (s fakeSnowflake) Connect(context.Context) (driver.Conn, error) { return fakeConnection{s}, nil }
func (s fakeSnowflake) Driver() driver.Driver                        { return nil }

type fakeConnection struct{ snowflake fakeSnowflake }

func (fakeConnection) Prepare(string) (driver.Stmt, error) { return nil, errors.ErrUnsupported }
func (fakeConnection) Begin() (driver.Tx, error)           { return nil, errors.ErrUnsupported }
func (fakeConnection) Close() error                        { return nil }
func (c fakeConnection) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &fakeRows{snowflake: c.snowflake}, nil
}

type fakeRows struct {
	snowflake fakeSnowflake
	next      int
}

func (r *fakeRows) Columns() []string { return []string{"number", "name"} }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(destination []driver.Value) error {
	if r.next == r.snowflake.count {
		if r.snowflake.err != nil {
			return r.snowflake.err
		}
		return io.EOF
	}
	destination[0], destination[1] = float64(r.next), nil
	r.next++
	return nil
}

var things = []graph.Dataset{{Name: "things"}}

// Neo4j has no stand-in, so these tests cover only what happens before a write.

func TestDatasetsWritesNothingWithoutRows(t *testing.T) {
	// Without a driver, a write would fail.
	if err := Datasets(context.Background(), sql.OpenDB(fakeSnowflake{}), nil, things); err != nil {
		t.Errorf("Datasets failed: %v", err)
	}
}

func TestDatasetsFailsWhenReadingFails(t *testing.T) {
	lost := errors.New("connection lost")
	db := sql.OpenDB(fakeSnowflake{count: 1, err: lost})
	if err := Datasets(context.Background(), db, nil, things); !errors.Is(err, lost) {
		t.Errorf("got error %v, want %v", err, lost)
	}
	if open := db.Stats().InUse; open != 0 {
		t.Errorf("%d query results were left open, want 0", open)
	}
}

func TestScanRecordNamesTheFields(t *testing.T) {
	result, err := sql.OpenDB(fakeSnowflake{count: 1}).Query("")
	if err != nil {
		t.Fatal(err)
	}
	defer result.Close()
	if !result.Next() {
		t.Fatalf("no row to convert: %v", result.Err())
	}
	got, err := scanRecord(result, []string{"number", "name"})
	if err != nil {
		t.Fatalf("scanRecord failed: %v", err)
	}
	if want := map[string]any{"number": 0.0, "name": nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("got record %v, want %v", got, want)
	}
}
