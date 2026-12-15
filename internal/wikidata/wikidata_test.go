package wikidata

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// newTestClient returns a client whose queries the handler answers.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &Client{endpoint: server.URL, http: server.Client()}
}

// answer returns a handler that answers every query with the bindings.
func answer(bindings string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"results": {"bindings": [%s]}}`, bindings)
	}
}

func TestStatements(t *testing.T) {
	client := newTestClient(t, answer(`
		{"item": {"value": "http://www.wikidata.org/entity/Q1"},
		 "property": {"value": "http://www.wikidata.org/entity/P169"},
		 "value": {"value": "http://www.wikidata.org/entity/Q2"},
		 "valueLabel": {"value": "Somebody"}},
		{"item": {"value": "http://www.wikidata.org/entity/Q1"},
		 "property": {"value": "http://www.wikidata.org/entity/P169"},
		 "value": {"value": "http://www.wikidata.org/entity/Q3"},
		 "valueLabel": {"value": "Q3"}},
		{"item": {"value": "http://www.wikidata.org/entity/Q1"},
		 "property": {"value": "http://www.wikidata.org/entity/P169"},
		 "value": {"value": "http://www.wikidata.org/.well-known/genid/abc"},
		 "valueLabel": {"value": "abc"}}`))
	got, err := client.Statements(context.Background(), []string{"Q1"}, []string{"P169"})
	if err != nil {
		t.Fatalf("Statements failed: %v", err)
	}
	want := []Statement{
		{ID: "Q1", Property: "P169", ValueID: "Q2", ValueName: "Somebody"},
		{ID: "Q1", Property: "P169", ValueID: "Q3"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got statements %v, want %v", got, want)
	}
}

func TestSummaries(t *testing.T) {
	client := newTestClient(t, answer(`
		{"item": {"value": "http://www.wikidata.org/entity/Q1"},
		 "description": {"value": "a company"}, "inceptionYear": {"value": "1975"}},
		{"item": {"value": "http://www.wikidata.org/entity/Q2"}}`))
	got, err := client.Summaries(context.Background(), []string{"Q1", "Q2"})
	if err != nil {
		t.Fatalf("Summaries failed: %v", err)
	}
	want := []Summary{{ID: "Q1", Description: "a company", InceptionYear: 1975}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got summaries %v, want %v", got, want)
	}
}

func TestStatementsAsksInBatches(t *testing.T) {
	asked := 0
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		asked += strings.Count(r.FormValue("query"), "wd:Q")
		answer("")(w, r)
	})
	ids := make([]string, batchSize+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("Q%d", i+1)
	}
	if _, err := client.Statements(context.Background(), ids, []string{"P169"}); err != nil {
		t.Fatalf("Statements failed: %v", err)
	}
	if asked != len(ids) {
		t.Errorf("asked about %d items, want %d", asked, len(ids))
	}
}

func TestQueryRetries(t *testing.T) {
	tests := []struct {
		name         string
		failures     int
		fail         http.HandlerFunc
		wantRequests int
		wantErr      bool
	}{
		{"rate limit", 2, status(http.StatusTooManyRequests), 3, false},
		{"result cut short", 1, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"results": {`) }, 2, false},
		{"lasting outage", maxAttempts, status(http.StatusBadGateway), maxAttempts, true},
		{"mistake in the query", 1, status(http.StatusBadRequest), 1, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				if requests <= test.failures {
					test.fail(w, r)
					return
				}
				answer("")(w, r)
			})
			_, err := client.query(context.Background(), "")
			if (err != nil) != test.wantErr {
				t.Errorf("got error %v, want an error: %t", err, test.wantErr)
			}
			if requests != test.wantRequests {
				t.Errorf("sent %d requests, want %d", requests, test.wantRequests)
			}
		})
	}
}

// status returns a handler that answers with only the status code.
func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}
