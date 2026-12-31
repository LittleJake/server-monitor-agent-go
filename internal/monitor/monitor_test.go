package monitor

import (
	"encoding/json"
	"testing"
)

func TestMonitor_NewMonitor(t *testing.T) {
	m := NewMonitor()
	if m == nil {
		t.Error("Expected non-nil monitor")
	}
}

func TestMonitor_GetThroughput(t *testing.T) {
	m := NewMonitor()
	throughput := m.GetThroughput()
	if throughput == "" {
		t.Error("Expected non-empty throughput")
	}
	t.Logf("Throughput: %s", throughput)
}

func TestMonitor_GetProcessNum(t *testing.T) {
	m := NewMonitor()
	num := m.GetProcessNum()
	if num == "" || num == "0" {
		t.Error("Expected non-zero process count")
	}
	t.Logf("Process count: %s", num)
}

func TestMonitor_GetCPUInfo(t *testing.T) {
	m := NewMonitor()
	cpuInfo := m.GetCPUInfo()
	if cpuInfo == "" || cpuInfo == "Unknown CPU" {
		t.Error("Expected valid CPU info")
	}
	t.Logf("CPU: %s", cpuInfo)
}

func TestMonitor_GetUptime(t *testing.T) {
	m := NewMonitor()
	uptime := m.GetUptime()
	if uptime == "" {
		t.Error("Expected non-empty uptime")
	}
	t.Logf("Uptime: %s", uptime)
}

func TestMonitor_GetLoadAvg(t *testing.T) {
	m := NewMonitor()
	loadAvg := m.GetLoadAvg()
	if loadAvg == "" {
		t.Error("Expected non-empty load average")
	}
	t.Logf("Load Average: %s", loadAvg)
}

func TestMonitor_GetDiskInfo(t *testing.T) {
	m := NewMonitor()
	diskInfo := m.GetDiskInfo("", "", "")
	if diskInfo == "" {
		t.Error("Expected non-empty disk info")
	}

	var disks map[string]interface{}
	if err := json.Unmarshal([]byte(diskInfo), &disks); err != nil {
		t.Fatalf("Failed to parse disk info: %v", err)
	}

	if len(disks) == 0 {
		t.Log("No disk partitions found")
	} else {
		t.Logf("Found %d disk partitions", len(disks))
	}
}

func TestMonitor_GetIO(t *testing.T) {
	m := NewMonitor()
	first := m.ioDelta(100, 200)
	if first != "{}" {
		t.Fatalf("first IO sample = %q, want {}", first)
	}

	second := m.ioDelta(130, 250)
	var result map[string]map[string]uint64
	if err := json.Unmarshal([]byte(second), &result); err != nil {
		t.Fatalf("Failed to parse IO stats: %v", err)
	}
	if got := result["read"]["bytes"]; got != 30 {
		t.Errorf("read delta = %d, want 30", got)
	}
	if got := result["write"]["bytes"]; got != 50 {
		t.Errorf("write delta = %d, want 50", got)
	}

	third := m.ioDelta(140, 280)
	if err := json.Unmarshal([]byte(third), &result); err != nil {
		t.Fatalf("Failed to parse subsequent IO stats: %v", err)
	}
	if got := result["read"]["bytes"]; got != 10 {
		t.Errorf("subsequent read delta = %d, want 10", got)
	}
	if got := result["write"]["bytes"]; got != 30 {
		t.Errorf("subsequent write delta = %d, want 30", got)
	}
}

func TestMonitor_GetNetwork(t *testing.T) {
	m := NewMonitor()
	network := m.GetNetwork()
	if network == "" {
		t.Error("Expected non-empty network stats")
	}
	t.Logf("Network: %s", network)
}

func TestMonitor_GetMemInfo(t *testing.T) {
	m := NewMonitor()
	memInfo := m.GetMemInfo()
	if memInfo == "" {
		t.Error("Expected non-empty memory info")
	}
	t.Logf("Memory: %s", memInfo)
}

func TestMonitor_GetAggregateStat(t *testing.T) {
	m := NewMonitor()
	stat := m.GetAggregateStat()

	requiredKeys := []string{
		"Battery", "Disk", "Fan", "IO",
		"Load", "Memory", "Network", "Ping", "Thermal",
	}

	for _, key := range requiredKeys {
		if _, exists := stat[key]; !exists {
			t.Errorf("Missing required key: %s", key)
		}
	}

	t.Logf("Generated stats with %d keys", len(stat))
}

func TestMonitor_Close(t *testing.T) {
	m := NewMonitor()
	m.Close()
	// Should not panic
	t.Log("Close completed successfully")
}
