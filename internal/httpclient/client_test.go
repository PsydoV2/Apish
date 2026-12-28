package httpclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, strings.Join([]string{r.Method, r.Host, strings.Join(r.Header["X-A"], ","), string(body)}, "|"))
	}))
	defer srv.Close()

	resp, err := Do(context.Background(), Request{
		Method:  "DELETE",
		URL:     srv.URL,
		Headers: http.Header{"X-A": {"1", "2"}, "Host": {"example.test"}},
		Body:    "hi",
	}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if want := "DELETE|example.test|1,2|hi"; resp.Body != want || resp.StatusCode != 418 {
		t.Errorf("got %d %q, want %q", resp.StatusCode, resp.Body, want)
	}
}

func TestDoLimitsBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, MaxBody+100))
	}))
	defer srv.Close()
	resp, err := Do(context.Background(), Request{Method: "GET", URL: srv.URL}, 10*time.Second)
	if err != nil || !resp.Truncated || resp.Size != MaxBody {
		t.Errorf("truncated=%v size=%d err=%v", resp.Truncated, resp.Size, err)
	}
}

func TestDoTimeoutAndCancel(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)

	_, err := Do(context.Background(), Request{Method: "GET", URL: srv.URL}, 30*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("timeout: got %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Do(ctx, Request{Method: "GET", URL: srv.URL}, time.Minute); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: got %v", err)
	}
}
