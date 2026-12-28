// Package httpclient sends the HTTP requests built in the TUI.
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MaxBody is the number of response body bytes read at most.
const MaxBody = 10 << 20

// Request is a fully resolved request, ready to be sent.
type Request struct {
	Method  string
	URL     string
	Headers http.Header
	Body    string
}

// Response is the result of a request.
type Response struct {
	StatusCode  int
	Status      string
	ContentType string
	Headers     http.Header
	Body        string
	Truncated   bool          // the body was larger than MaxBody
	Duration    time.Duration // until the body was read completely
	Size        int
}

// Do sends r. It is aborted when ctx is canceled or timeout has passed.
func Do(ctx context.Context, r Request, timeout time.Duration) (Response, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var body io.Reader
	if r.Body != "" {
		body = strings.NewReader(r.Body)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, body)
	if err != nil {
		return Response{}, fmt.Errorf("failed to create request: %w", err)
	}
	for k, vals := range r.Headers {
		req.Header[k] = vals
	}
	// net/http ignores a Host header and uses the field instead.
	if host := req.Header.Get("Host"); host != "" {
		req.Host = host
	}

	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Response{}, wrap("failed to send request", err, timeout)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return Response{}, wrap("failed to read response body", err, timeout)
	}
	truncated := len(data) > MaxBody
	if truncated {
		data = data[:MaxBody]
	}

	return Response{
		StatusCode:  resp.StatusCode,
		Status:      resp.Status,
		ContentType: resp.Header.Get("Content-Type"),
		Headers:     resp.Header,
		Body:        string(data),
		Truncated:   truncated,
		Duration:    time.Since(start),
		Size:        len(data),
	}, nil
}

func wrap(msg string, err error, timeout time.Duration) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%s: timeout after %s: %w", msg, timeout, err)
	}
	return fmt.Errorf("%s: %w", msg, err)
}
