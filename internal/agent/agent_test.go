package agent

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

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
