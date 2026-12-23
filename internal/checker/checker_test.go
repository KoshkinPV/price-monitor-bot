package checker

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCheckAllExtractsPriceAndAvailability(t *testing.T) {
	c := New(5*time.Second, 2)
	c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.String() {
		case "https://shop.test/widget-a":
			body = `<html><body><h1>Widget</h1><span class="price">$49.90</span> In stock</body></html>`
		case "https://shop.test/widget-b":
			body = `<html><body><h1>Widget</h1><span class="price">$55.00</span> Sold out</body></html>`
		default:
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("not found")),
				Header:     make(http.Header),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
		}, nil
	})

	results := c.CheckAll(context.Background(), []Target{
		{
			Name:       "Widget A",
			URL:        "https://shop.test/widget-a",
			PriceRegex: `\$([0-9]+\.[0-9]{2})`,
			Keyword:    "In stock",
		},
		{
			Name:       "Widget B",
			URL:        "https://shop.test/widget-b",
			PriceRegex: `\$([0-9]+\.[0-9]{2})`,
			Keyword:    "In stock",
		},
	})

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	byName := make(map[string]Result, len(results))
	for _, r := range results {
		if r.Err != nil {
			t.Fatalf("unexpected error for %s: %v", r.Target.Name, r.Err)
		}
		byName[r.Target.Name] = r
	}

	if !byName["Widget A"].Available || byName["Widget A"].Price != "49.90" {
		t.Fatalf("unexpected Widget A result: %+v", byName["Widget A"])
	}
	if byName["Widget B"].Available || byName["Widget B"].Price != "55.00" {
		t.Fatalf("unexpected Widget B result: %+v", byName["Widget B"])
	}
}
