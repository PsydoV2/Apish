package webhook

import (
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestCapture(t *testing.T) {
	s, err := Listen("127.0.0.1", 0)
	if err != nil {
		t.Fatal(err)
	}
	base := "http://" + s.Addr().String()

	resp, err := http.Post(base+"/hook?x=1", "application/json", strings.NewReader(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	req, ok, err := s.Next()
	if !ok || err != nil || req.Method != "POST" || req.Path != "/hook?x=1" || req.Body != `{"a":1}` {
		t.Errorf("got %+v, %v, %v", req, ok, err)
	}

	resp, err = http.Post(base, "text/plain", strings.NewReader(strings.Repeat("x", maxBody+1)))
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode != http.StatusRequestEntityTooLarge {
			t.Errorf("oversized body: status %d", resp.StatusCode)
		}
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Next(); ok || err != nil {
		t.Errorf("after Close: ok=%v err=%v", ok, err)
	}
}

func TestPortInUse(t *testing.T) {
	s, err := Listen("127.0.0.1", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := Listen("127.0.0.1", s.Addr().(*net.TCPAddr).Port); err == nil {
		t.Error("expected an error for a port in use")
	}
}
