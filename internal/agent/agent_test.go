package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LittleJake/server-monitor-agent-go/internal/config"
)

func TestNewAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/country":
			fmt.Fprint(w, `{"country_name":"Test Country","country_code":"TC"}`)
		default:
			fmt.Fprint(w, "192.0.2.1")
		}
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:      "redis",
		ReportTime:      60,
		RetentionTime:   86400,
		AliveCheckTime:  600,
		SocketTimeout:   1,
		LogLevel:        "ERROR",
		ExecDir:         t.TempDir(),
		IPv4API:         server.URL + "/ip",
		IPv6API:         server.URL + "/ip",
		IPInfoAPIs:      []string{server.URL + "/country"},
		DiskExclude:     "/run,/sys,/boot",
		DiskFSExclude:   "tmpfs",
		DiskOptsExclude: "ro",
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	if agent == nil {
		t.Fatal("NewAgent() returned a nil agent")
	}
	defer agent.Shutdown()
	if agent.ipv4 != "192.0.2.1" {
		t.Errorf("IPv4 = %q, want %q", agent.ipv4, "192.0.2.1")
	}
	if agent.countryRetryInterval != 5*time.Minute {
		t.Errorf("countryRetryInterval = %s, want %s", agent.countryRetryInterval, 5*time.Minute)
	}
}

func TestAgentGetInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"country_name":"Test Country","country_code":"TC"}`)
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPv4API:       server.URL,
		IPv6API:       server.URL,
		IPInfoAPIs:    []string{server.URL},
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	if agent == nil {
		t.Fatal("NewAgent() returned a nil agent")
	}
	defer agent.Shutdown()

	info := agent.getInfo()
	requiredKeys := []string{
		"Connection", "Country", "Country Code", "CPU", "IPV4",
		"Load Average", "Process", "System Version", "Throughput",
		"Update Time", "Uptime", "Agent Version",
	}
	for _, key := range requiredKeys {
		if _, exists := info[key]; !exists {
			t.Errorf("Missing required key: %s", key)
		}
	}
	if info["Country"] != "Test Country" {
		t.Errorf("Country = %v, want %q", info["Country"], "Test Country")
	}
}

func TestNewAgentRejectsNilConfig(t *testing.T) {
	if _, err := NewAgent(nil); err == nil {
		t.Fatal("NewAgent(nil) returned no error")
	}
}

func TestFetchCountrySkipsInvalidResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/status500":
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"country_name":"Should Ignore","country_code":"SI"}`)
		case "/status429":
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"country_name":"Rate Limited","country_code":"RL"}`)
		case "/error-json":
			fmt.Fprint(w, `{"success":false}`)
		case "/empty":
			fmt.Fprint(w, `{"country_name":"","country_code":""}`)
		case "/unknown":
			fmt.Fprint(w, `{"country_name":"Unknown","country_code":"Unknown"}`)
		case "/non-string":
			fmt.Fprint(w, `{"country_name":123,"country_code":true}`)
		case "/valid":
			fmt.Fprint(w, `{"country_name":"Test Country","country_code":"TC"}`)
		default:
			fmt.Fprint(w, "192.0.2.1")
		}
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPv4API:       server.URL + "/ip",
		IPv6API:       server.URL + "/ip",
		IPInfoAPIs: []string{
			server.URL + "/status500",
			server.URL + "/status429",
			server.URL + "/error-json",
			server.URL + "/empty",
			server.URL + "/unknown",
			server.URL + "/non-string",
			server.URL + "/valid",
		},
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	defer agent.Shutdown()

	if !agent.hasCountry() {
		t.Fatal("expected agent.hasCountry() to be true after falling back to valid API")
	}
	name, code := agent.getCountry()
	if name != "Test Country" || code != "TC" {
		t.Fatalf("country = (%q, %q), want (%q, %q)", name, code, "Test Country", "TC")
	}

	// Verify error returned when all APIs return invalid responses.
	invalidAgent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPv4API:       server.URL + "/ip",
		IPv6API:       server.URL + "/ip",
		IPInfoAPIs: []string{
			server.URL + "/status500",
			server.URL + "/status429",
			server.URL + "/error-json",
			server.URL + "/empty",
			server.URL + "/unknown",
			server.URL + "/non-string",
		},
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	defer invalidAgent.Shutdown()

	if invalidAgent.hasCountry() {
		t.Fatal("expected invalidAgent.hasCountry() to be false")
	}
	if err := invalidAgent.fetchCountry(context.Background()); err == nil {
		t.Fatal("expected fetchCountry() to return error when all APIs are invalid")
	}
}

func TestRetryFetchCountryUntilSuccess(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/country":
			// 1st call (NewAgent) and 2nd call (first retry tick) fail; 3rd call succeeds.
			if attempts.Add(1) < 3 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			fmt.Fprint(w, `{"country_name":"Retry Country","country_code":"RC"}`)
		default:
			fmt.Fprint(w, "192.0.2.1")
		}
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPv4API:       server.URL + "/ip",
		IPv6API:       server.URL + "/ip",
		IPInfoAPIs:    []string{server.URL + "/country"},
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	defer agent.Shutdown()

	if agent.hasCountry() {
		t.Fatal("expected initial hasCountry() to be false")
	}
	agent.countryRetryInterval = 20 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	agent.retryFetchCountry(ctx)

	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
	info := agent.getInfo()
	if info["Country"] != "Retry Country" || info["Country Code"] != "RC" {
		t.Fatalf("info country = (%v, %v), want (%q, %q)", info["Country"], info["Country Code"], "Retry Country", "RC")
	}

	// Ensure no further requests happen after retryFetchCountry returned.
	time.Sleep(60 * time.Millisecond)
	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts after stop = %d, want 3", got)
	}
}

func TestRetryFetchCountryStopsOnCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/country":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			fmt.Fprint(w, "192.0.2.1")
		}
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPv4API:       server.URL + "/ip",
		IPv6API:       server.URL + "/ip",
		IPInfoAPIs:    []string{server.URL + "/country"},
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	defer agent.Shutdown()

	agent.countryRetryInterval = 20 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		agent.retryFetchCountry(ctx)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("retryFetchCountry did not stop promptly on context cancel")
	}
}

func TestRunRetriesCountryAndReportsUpdatedCountry(t *testing.T) {
	var countryAttempts atomic.Int32
	reportedCountry := make(chan [2]string, 10)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ip":
			fmt.Fprint(w, "192.0.2.1")
		case r.URL.Path == "/country":
			// Fail initial NewAgent fetch; succeed on retry.
			if countryAttempts.Add(1) < 2 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			fmt.Fprint(w, `{"country_name":"Eventual Country","country_code":"EC"}`)
		case strings.HasPrefix(r.URL.Path, "/api/report/hash/"),
			strings.HasPrefix(r.URL.Path, "/api/report/collection/"):
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "ok")
		case strings.HasPrefix(r.URL.Path, "/api/report/info/"):
			var payload map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&payload); err == nil {
				name, _ := payload["Country"].(string)
				code, _ := payload["Country Code"].(string)
				select {
				case reportedCountry <- [2]string{name, code}:
				default:
				}
			}
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "ok")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:    "http",
		ServerURL:     server.URL,
		ServerToken:   "test-token",
		ReportTime:    1,
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPv4API:       server.URL + "/ip",
		IPv6API:       server.URL + "/ip",
		IPInfoAPIs:    []string{server.URL + "/country"},
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}

	if agent.hasCountry() {
		t.Fatal("expected initial hasCountry() to be false")
	}
	agent.countryRetryInterval = 20 * time.Millisecond

	runErr := make(chan error, 1)
	go func() {
		runErr <- agent.Run()
	}()

	deadline := time.After(4 * time.Second)
	gotExpected := false
	for !gotExpected {
		select {
		case pair := <-reportedCountry:
			if pair[0] == "Eventual Country" && pair[1] == "EC" {
				gotExpected = true
			}
		case <-deadline:
			agent.Shutdown()
			<-runErr
			t.Fatal("timed out waiting for Run() to report updated country")
		}
	}

	agent.Shutdown()
	if err := <-runErr; err != nil {
		t.Fatalf("Run() returned unexpected error: %v", err)
	}
}

func TestFetchIPValidation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/status502":
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprint(w, "192.0.2.1")
		case "/html":
			fmt.Fprint(w, "<html><body>error</body></html>")
		case "/invalid":
			fmt.Fprint(w, "not-an-ip")
		case "/v4":
			fmt.Fprint(w, " 192.0.2.10 \n")
		case "/v6":
			fmt.Fprint(w, "2001:db8::1\n")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPv4API:       server.URL + "/v4",
		IPv6API:       server.URL + "/v6",
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	defer agent.Shutdown()

	if agent.ipv4 != "192.0.2.10" {
		t.Errorf("ipv4 = %q, want %q", agent.ipv4, "192.0.2.10")
	}
	if agent.ipv6 != "2001:db8::1" {
		t.Errorf("ipv6 = %q, want %q", agent.ipv6, "2001:db8::1")
	}

	ctx := context.Background()
	for _, path := range []string{"/status502", "/html", "/invalid", ""} {
		url := ""
		if path != "" {
			url = server.URL + path
		}
		if got := agent.fetchIP(ctx, url); got != "" {
			t.Errorf("fetchIP(%q) = %q, want empty string", path, got)
		}
	}
}

func TestFetchIPInfoRunsConcurrently(t *testing.T) {
	const delay = 200 * time.Millisecond
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(delay)
		switch r.URL.Path {
		case "/v4":
			fmt.Fprint(w, "192.0.2.1")
		case "/v6":
			fmt.Fprint(w, "2001:db8::1")
		case "/country":
			fmt.Fprint(w, `{"country_name":"Concurrent Country","country_code":"CC"}`)
		}
	}))
	defer server.Close()

	start := time.Now()
	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 2,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPv4API:       server.URL + "/v4",
		IPv6API:       server.URL + "/v6",
		IPInfoAPIs:    []string{server.URL + "/country"},
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	defer agent.Shutdown()

	if elapsed >= 2*delay+100*time.Millisecond {
		t.Errorf("fetchIPInfo took %s, expected concurrent execution closer to %s", elapsed, delay)
	}
	if agent.ipv4 != "192.0.2.1" || agent.ipv6 != "2001:db8::1" || !agent.hasCountry() {
		t.Fatalf("unexpected fetched info: v4=%q v6=%q hasCountry=%v", agent.ipv4, agent.ipv6, agent.hasCountry())
	}
}

func TestAgentShutdownIdempotentAndConcurrent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"country_name":"Test Country","country_code":"TC"}`)
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPInfoAPIs:    []string{server.URL},
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			agent.Shutdown()
		}()
	}
	wg.Wait()
}

func TestParseCountryFieldsAndGeoJS(t *testing.T) {
	// ipwho.is format
	name, code := parseCountryFields(map[string]interface{}{
		"success":      true,
		"country":      "China",
		"country_code": "CN",
	})
	if name != "China" || code != "CN" {
		t.Errorf("ipwho.is = (%q, %q), want (%q, %q)", name, code, "China", "CN")
	}

	// get.geojs.io format
	name, code = parseCountryFields(map[string]interface{}{
		"country":   "CN",
		"country_3": "CHN",
		"name":      "China",
	})
	if name != "China" || code != "CN" {
		t.Errorf("geojs = (%q, %q), want (%q, %q)", name, code, "China", "CN")
	}

	// success: false should be skipped
	name, code = parseCountryFields(map[string]interface{}{
		"success":      false,
		"country":      "Ignored",
		"country_code": "IG",
	})
	if name != "" || code != "" {
		t.Errorf("success=false = (%q, %q), want empty", name, code)
	}

	// Test end-to-end GeoJS special-region formatting and error reporting
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/geojs-tw":
			fmt.Fprint(w, `{"country":"TW","name":"Taiwan"}`)
		case "/geojs-hk":
			fmt.Fprint(w, `{"country":"HK","name":"Hong Kong"}`)
		case "/rate-limit":
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"success":false,"message":"Rate limit exceeded"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
		IPInfoAPIs:    []string{server.URL + "/geojs-tw"},
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	defer agent.Shutdown()

	if name, code := agent.getCountry(); name != "Taiwan Province" || code != "CN" {
		t.Errorf("geojs Taiwan = (%q, %q), want (%q, %q)", name, code, "Taiwan Province", "CN")
	}

	agent.config.IPInfoAPIs = []string{server.URL + "/geojs-hk"}
	if err := agent.fetchCountry(context.Background()); err != nil {
		t.Fatalf("fetchCountry(geojs-hk) returned error: %v", err)
	}
	if name, code := agent.getCountry(); name != "Hong Kong, SAR" || code != "HK" {
		t.Errorf("geojs Hong Kong = (%q, %q), want (%q, %q)", name, code, "Hong Kong, SAR", "HK")
	}

	agent.config.IPInfoAPIs = []string{server.URL + "/rate-limit"}
	err = agent.fetchCountry(context.Background())
	if err == nil {
		t.Fatal("expected fetchCountry(rate-limit) to return error")
	}
	if !strings.Contains(err.Error(), server.URL+"/rate-limit") || !strings.Contains(err.Error(), "HTTP 429") {
		t.Errorf("fetchCountry error = %q, want URL and HTTP 429", err.Error())
	}
}

func TestGetInfoFormattingDefaultsAndIPv6Mask(t *testing.T) {
	agent, err := NewAgent(&config.Config{
		ReportMode:    "redis",
		SocketTimeout: 1,
		LogLevel:      "ERROR",
		ExecDir:       t.TempDir(),
	})
	if err != nil {
		t.Fatalf("NewAgent() returned error: %v", err)
	}
	defer agent.Shutdown()

	if agent.hasCountry() {
		t.Fatal("expected hasCountry() to be false when unfetched")
	}

	info := agent.getInfo()
	if info["Country"] != "Unknown" || info["Country Code"] != "Unknown" {
		t.Errorf("unfetched country = (%v, %v), want (Unknown, Unknown)", info["Country"], info["Country Code"])
	}
	if info["IPV4"] != "None" || info["IPV6"] != "None" {
		t.Errorf("empty IPs = (%v, %v), want (None, None)", info["IPV4"], info["IPV6"])
	}

	agent.ipv6 = "2001:db8::1"
	if got := agent.getInfo()["IPV6"]; got != "*:*:*:1" {
		t.Errorf("masked IPV6 (2001:db8::1) = %v, want %q", got, "*:*:*:1")
	}

	agent.ipv6 = "2408:8956:3210:2482:8703:6a27:ac1d:b968"
	if got := agent.getInfo()["IPV6"]; got != "*:*:*:*:*:*:*:b968" {
		t.Errorf("masked IPV6 (full) = %v, want %q", got, "*:*:*:*:*:*:*:b968")
	}
}
