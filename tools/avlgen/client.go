package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// userAgent identifies the tool to the wiki. It deliberately carries no
// personal data.
const userAgent = "teltonika-protocol-avlgen"

// maxResponse caps a response body; the largest pages are around 1 MiB of JSON.
const maxResponse = 64 << 20

// client is a sequential, polite MediaWiki API client.
type client struct {
	http    *http.Client
	apiURL  string
	delay   time.Duration // pause before every request after the first
	retries int           // extra attempts after the first failure
	backoff time.Duration // base of the exponential backoff between attempts
	// sleep waits for d or until ctx is done; tests replace it.
	sleep func(ctx context.Context, d time.Duration) error
	sent  int
}

// newClient returns a client for the api.php endpoint at apiURL.
func newClient(apiURL string, delay time.Duration, retries int) *client {
	return &client{
		http:    &http.Client{Timeout: 90 * time.Second},
		apiURL:  apiURL,
		delay:   delay,
		retries: retries,
		backoff: 2 * time.Second,
		sleep:   sleepCtx,
	}
}

// sleepCtx waits for d or until ctx is cancelled.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// retryableError marks a failure worth another attempt; after is the delay the
// server asked for through Retry-After, or 0.
type retryableError struct {
	err   error
	after time.Duration
}

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

// deniedError means the server refused the request (HTTP 401 or 403). It is
// never retried: the caller should try another source.
type deniedError struct{ err error }

func (e *deniedError) Error() string { return e.err.Error() }
func (e *deniedError) Unwrap() error { return e.err }

// getJSON GETs url and decodes the JSON body into v, with the retry policy of
// get. A body that is not valid JSON is an error that is not retried.
func (c *client) getJSON(ctx context.Context, url string, v any) error {
	body, err := c.get(ctx, url)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decoding response of %s: %w", url, err)
	}
	return nil
}

// get GETs url and returns the body, retrying transient failures (network
// errors, HTTP 429 and 5xx) with exponential backoff. Every request is
// preceded by the configured delay, except the very first one. HTTP 401 and 403
// fail at once with a *deniedError.
func (c *client) get(ctx context.Context, url string) ([]byte, error) {
	var err error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if c.sent > 0 || attempt > 0 {
			wait := c.delay
			if attempt > 0 {
				wait = c.backoff << (attempt - 1)
				var re *retryableError
				if errors.As(err, &re) && re.after > wait {
					wait = re.after
				}
			}
			if serr := c.sleep(ctx, wait); serr != nil {
				return nil, serr
			}
		}
		c.sent++
		var body []byte
		body, err = c.once(ctx, url)
		var re *retryableError
		if err == nil {
			return body, nil
		}
		if !errors.As(err, &re) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("giving up after %d attempts: %w", c.retries+1, err)
}

// once performs a single GET and returns the body.
func (c *client) once(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &retryableError{err: fmt.Errorf("GET %s: %w", url, err)}
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, &deniedError{err: fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)}
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		secs, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return nil, &retryableError{
			err:   fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode),
			after: time.Duration(secs) * time.Second,
		}
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return nil, &retryableError{err: fmt.Errorf("reading %s: %w", url, err)}
	}
	return body, nil
}
