package harness

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"deck2/internal/egress"
)

// HangingService answers the requests numbered in hang only when released, like a service deck lost the
// answer of; release(0) frees all of them.
func HangingService(t *testing.T, hang ...int) (*Service, func(n int)) {
	t.Helper()
	gates := map[int]chan struct{}{}
	for _, n := range hang {
		gates[n] = make(chan struct{})
	}
	var mu sync.Mutex
	release := func(n int) {
		mu.Lock()
		defer mu.Unlock()
		for k, g := range gates {
			if n == 0 || n == k {
				close(g)
				delete(gates, k)
			}
		}
	}
	svc := NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		mu.Lock()
		g := gates[n]
		mu.Unlock()
		if g != nil {
			<-g
		}
		JsonReply(w, fmt.Sprintf(`{"id": "job-%d"}`, n))
	})
	t.Cleanup(func() { release(0) })
	return svc, release
}

// trustTestTLS makes the tools of deck trust the certificate of test servers on https, as a public service's.
func trustTestTLS() {
	s := httptest.NewTLSServer(http.NotFoundHandler())
	defer s.Close()
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	pool.AddCert(s.Certificate())
	egress.Outbound.TLSClientConfig = &tls.Config{RootCAs: pool}
}

// Service is a fake outside service: it keeps every request it got and answers with its handler.
type Service struct {
	*httptest.Server
	mu   sync.Mutex
	seen []seenRequest
}

type seenRequest struct {
	Method, Host, Path, Body string
	Header                   http.Header
}

// ServiceOption changes how NewService stands its service.
type ServiceOption func(*serviceSetup)

type serviceSetup struct{ private bool }

// Private leaves the service on its loopback address, not standing for a public one.
func Private() ServiceOption { return func(s *serviceSetup) { s.private = true } }

func NewService(t *testing.T, h func(w http.ResponseWriter, r *http.Request, n int), opts ...ServiceOption) *Service {
	t.Helper()
	var setup serviceSetup
	for _, o := range opts {
		o(&setup)
	}
	s := &Service{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(b))
		s.mu.Lock()
		s.seen = append(s.seen, seenRequest{Method: r.Method, Host: r.Host, Path: r.URL.RequestURI(), Body: string(b), Header: r.Header.Clone()})
		n := len(s.seen)
		s.mu.Unlock()
		h(w, r, n)
	}))
	t.Cleanup(s.Close)
	if !setup.private {
		egress.AsPublic(t, s.Listener.Addr().String())
	}
	return s
}

func (s *Service) Requests() []seenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seenRequest{}, s.seen...)
}

// To are the requests the service got on paths that start with prefix.
func (s *Service) To(prefix string) []seenRequest {
	var out []seenRequest
	for _, r := range s.Requests() {
		if strings.HasPrefix(r.Path, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func JsonReply(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}
