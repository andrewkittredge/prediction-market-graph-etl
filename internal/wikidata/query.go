package wikidata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// maxAttempts is how often a query is sent before its failure is final.
const maxAttempts = 5

// binding is one row of a result: the value of each variable that has one.
type binding map[string]struct {
	Value string `json:"value"`
}

// retryableError is a failure that may not happen again.
type retryableError struct {
	err error
	// wait is how long the service asked to be left alone, 0 if it didn't say.
	wait time.Duration
}

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

// query runs the SPARQL and returns its rows. Wikidata limits how fast it is
// queried and is sometimes overloaded, so it retries what may pass: after the
// time the service asks for, or else after twice as long each time.
func (c *Client) query(ctx context.Context, sparql string) ([]binding, error) {
	wait := c.firstWait
	for attempt := 1; ; attempt++ {
		rows, err := c.send(ctx, sparql)
		if err == nil {
			return rows, nil
		}
		var retryable *retryableError
		if attempt == maxAttempts || ctx.Err() != nil || !errors.As(err, &retryable) {
			return nil, fmt.Errorf("querying Wikidata, attempt %d: %w", attempt, err)
		}
		pause := max(wait, retryable.wait)
		log.Printf("Wikidata: %v; trying again in %s", err, pause)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(pause):
		}
		wait *= 2
	}
}

// send runs the SPARQL once.
func (c *Client) send(ctx context.Context, sparql string) ([]binding, error) {
	// A POST, because the list of items can be too long for a URL.
	form := url.Values{"query": {sparql}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/sparql-results+json")
	request.Header.Set("User-Agent", userAgent)

	response, err := c.http.Do(request)
	if err != nil {
		return nil, &retryableError{err: err}
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		// The start of the body says what is wrong with a query.
		body, _ := io.ReadAll(io.LimitReader(response.Body, 300))
		err := fmt.Errorf("%s: %s", response.Status, body)
		if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
			// Retry-After can also be a date, which is ignored.
			seconds, _ := strconv.Atoi(response.Header.Get("Retry-After"))
			return nil, &retryableError{err: err, wait: time.Duration(seconds) * time.Second}
		}
		return nil, err
	}

	var result struct {
		Results struct {
			Bindings []binding `json:"bindings"`
		} `json:"results"`
	}
	// A query that times out after its first rows still has status 200, but the
	// JSON breaks off.
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, &retryableError{err: fmt.Errorf("reading the result: %w", err)}
	}
	return result.Results.Bindings, nil
}
