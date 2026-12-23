package checker

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const maxBodyBytes = 2 << 20 // 2 MiB limit per page

type Target struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	PriceRegex string `json:"price_regex,omitempty"`
	Keyword    string `json:"keyword,omitempty"`
}

type Result struct {
	Target     Target
	StatusCode int
	Available  bool
	Price      string
	CheckedAt  time.Time
	Err        error
}

type Checker struct {
	client  *http.Client
	workers int
}

func New(timeout time.Duration, workers int) *Checker {
	if workers <= 0 {
		workers = 4
	}
	return &Checker{
		client: &http.Client{
			Timeout: timeout,
		},
		workers: workers,
	}
}

// CheckAll fetches all targets concurrently using a bounded worker pool.
func (c *Checker) CheckAll(ctx context.Context, targets []Target) []Result {
	jobs := make(chan Target, len(targets))
	results := make([]Result, 0, len(targets))
	var mu sync.Mutex
	var wg sync.WaitGroup

	workerCount := c.workers
	if workerCount > len(targets) {
		workerCount = len(targets)
	}
	if workerCount == 0 {
		return nil
	}

	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for target := range jobs {
				res := c.checkOne(ctx, target)
				mu.Lock()
				results = append(results, res)
				mu.Unlock()
			}
		}()
	}

	for _, t := range targets {
		jobs <- t
	}
	close(jobs)
	wg.Wait()

	return results
}

func (c *Checker) checkOne(ctx context.Context, target Target) Result {
	res := Result{
		Target:    target,
		CheckedAt: time.Now().UTC(),
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL, nil)
	if err != nil {
		res.Err = err
		return res
	}
	req.Header.Set("User-Agent", "price-monitor-bot/1.0")

	resp, err := c.client.Do(req)
	if err != nil {
		res.Err = err
		return res
	}
	defer resp.Body.Close()

	res.StatusCode = resp.StatusCode
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		res.Err = err
		return res
	}
	body := string(bodyBytes)

	res.Available = resp.StatusCode >= 200 && resp.StatusCode < 300
	if res.Available && target.Keyword != "" {
		res.Available = strings.Contains(body, target.Keyword)
	}

	if target.PriceRegex != "" {
		re, err := regexp.Compile(target.PriceRegex)
		if err != nil {
			res.Err = err
			return res
		}
		matches := re.FindStringSubmatch(body)
		if len(matches) >= 2 {
			res.Price = matches[1]
		} else if len(matches) == 1 {
			res.Price = matches[0]
		}
	}

	return res
}
