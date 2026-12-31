package reporter

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPReporterSend(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "test-token" {
			t.Errorf("Authorization = %q, want test-token", got)
		}
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Errorf("read request body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	reporter := NewHTTPReporter(&HTTPConfig{
		ServerURL:   server.URL + "/",
		ServerToken: "test-token",
		Timeout:     time.Second,
	})
	defer reporter.Close()

	if err := reporter.Send(map[string]interface{}{"cpu": "ok"}, map[string]interface{}{"host": "test"}); err != nil {
		t.Fatalf("Send() returned error: %v", err)
	}
	want := []string{"/hash", "/info", "/collection"}
	if len(requests) != len(want) {
		t.Fatalf("sent %d requests, want %d: %v", len(requests), len(want), requests)
	}
	for i := range want {
		if requests[i] != want[i] {
			t.Errorf("request %d path = %q, want %q", i, requests[i], want[i])
		}
	}
}

func TestHTTPReporterSendReturnsServerError(t *testing.T) {
	var collectionRequested bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/info" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path == "/collection" {
			collectionRequested = true
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	reporter := NewHTTPReporter(&HTTPConfig{ServerURL: server.URL, Timeout: time.Second})
	defer reporter.Close()

	err := reporter.Send(map[string]interface{}{}, map[string]interface{}{})
	if err == nil {
		t.Fatal("Send() returned no error for a failed HTTP request")
	}
	if !strings.Contains(err.Error(), "/info") || !strings.Contains(err.Error(), "503") {
		t.Errorf("Send() error = %q, want endpoint and HTTP status", err)
	}
	if collectionRequested {
		t.Error("collection request was sent after the info request failed")
	}
}

func TestHTTPReporterSendReturnsMarshalError(t *testing.T) {
	reporter := NewHTTPReporter(&HTTPConfig{ServerURL: "http://127.0.0.1", Timeout: time.Second})
	defer reporter.Close()

	err := reporter.Send(map[string]interface{}{"unsupported": func() {}}, map[string]interface{}{})
	if err == nil {
		t.Fatal("Send() returned no error for unmarshalable data")
	}
}

func TestNewRedisReporterWithCustomTLSConfig(t *testing.T) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	reporter, err := NewRedisReporter(&RedisConfig{
		Host:          "127.0.0.1",
		Port:          "6379",
		SSL:           true,
		TLSConfig:     tlsCfg,
		SocketTimeout: 1,
	}, "test-uuid")
	if err != nil {
		t.Fatalf("NewRedisReporter() returned error: %v", err)
	}
	if reporter == nil {
		t.Fatal("NewRedisReporter() returned nil")
	}
	if err := reporter.Close(); err != nil {
		t.Fatalf("Close() returned error: %v", err)
	}
}

func TestHTTPReporterSendWithUUID(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	reporter := NewHTTPReporter(&HTTPConfig{
		ServerURL: server.URL,
		UUID:      "abc123",
		Timeout:   time.Second,
	})
	defer reporter.Close()

	if err := reporter.Send(map[string]interface{}{"cpu": "ok"}, map[string]interface{}{"host": "test"}); err != nil {
		t.Fatalf("Send() returned error: %v", err)
	}
	want := []string{
		"/api/report/hash/abc123",
		"/api/report/info/abc123",
		"/api/report/collection/abc123",
	}
	if len(requests) != len(want) {
		t.Fatalf("sent %d requests, want %d: %v", len(requests), len(want), requests)
	}
	for i := range want {
		if requests[i] != want[i] {
			t.Errorf("request %d path = %q, want %q", i, requests[i], want[i])
		}
	}
}
