// Package webhook implements the local server that captures incoming requests.
package webhook

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// maxBody is the largest request body accepted.
const maxBody = 5 << 20

// Request holds everything captured from a single incoming HTTP request.
type Request struct {
	Method  string
	Path    string // including the query string
	Headers http.Header
	Body    string
	Time    time.Time
}

// Server is a running webhook catcher.
type Server struct {
	srv  *http.Server
	addr net.Addr
	ch   chan Request
	done chan struct{}
	once sync.Once
	err  error // set before done is closed
}

// Listen starts capturing requests on host:port. An empty host means all
// interfaces. Errors such as a port already in use are returned immediately.
func Listen(host string, port int) (*Server, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("failed to listen on port %d: %w", port, err)
	}
	s := &Server{
		addr: ln.Addr(),
		ch:   make(chan Request, 64),
		done: make(chan struct{}),
	}
	s.srv = &http.Server{
		Handler:           http.HandlerFunc(s.handle),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
	}
	go func() {
		err := s.srv.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		s.stop(err)
	}()
	return s, nil
}

// Addr returns the address the server listens on.
func (s *Server) Addr() net.Addr { return s.addr }

// Next blocks until a request arrives. ok is false once the server has stopped;
// err then tells why, and is nil after Close.
func (s *Server) Next() (req Request, ok bool, err error) {
	select {
	case req = <-s.ch:
		return req, true, nil
	case <-s.done:
		return Request{}, false, s.err
	}
}

// Close stops the server.
func (s *Server) Close() error {
	s.stop(nil)
	if err := s.srv.Close(); err != nil {
		return fmt.Errorf("failed to stop webhook server: %w", err)
	}
	return nil
}

func (s *Server) stop(err error) {
	s.once.Do(func() {
		s.err = err
		close(s.done)
	})
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		status := http.StatusBadRequest
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(w, http.StatusText(status), status)
		return
	}

	req := Request{
		Method:  r.Method,
		Path:    r.URL.RequestURI(),
		Headers: r.Header.Clone(),
		Body:    string(body),
		Time:    time.Now(),
	}
	select {
	case s.ch <- req:
	default:
		// The UI does not keep up. Tell the sender, so that it can retry.
		http.Error(w, "apish is busy", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// A failed write only means that the sender is already gone.
	_, _ = io.WriteString(w, `{"status":"received","message":"apish webhook catcher"}`)
}
