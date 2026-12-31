package monitor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/net"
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
	first := m.ioDelta(ioCounters{
		readBytes: 100, readCount: 10, readTime: 5,
		writeBytes: 200, writeCount: 20, writeTime: 8,
	})
	var result map[string]map[string]uint64
	if err := json.Unmarshal([]byte(first), &result); err != nil {
		t.Fatalf("Failed to parse first IO stats: %v", err)
	}
	for _, dir := range []string{"read", "write"} {
		for _, field := range []string{"bytes", "count", "time"} {
			if got := result[dir][field]; got != 0 {
				t.Errorf("first %s.%s = %d, want 0", dir, field, got)
			}
		}
	}

	second := m.ioDelta(ioCounters{
		readBytes: 130, readCount: 13, readTime: 7,
		writeBytes: 250, writeCount: 25, writeTime: 12,
	})
	if err := json.Unmarshal([]byte(second), &result); err != nil {
		t.Fatalf("Failed to parse IO stats: %v", err)
	}
	if result["read"]["bytes"] != 30 || result["read"]["count"] != 3 || result["read"]["time"] != 2 {
		t.Errorf("read delta = %v, want bytes=30 count=3 time=2", result["read"])
	}
	if result["write"]["bytes"] != 50 || result["write"]["count"] != 5 || result["write"]["time"] != 4 {
		t.Errorf("write delta = %v, want bytes=50 count=5 time=4", result["write"])
	}

	third := m.ioDelta(ioCounters{
		readBytes: 140, readCount: 15, readTime: 10,
		writeBytes: 280, writeCount: 29, writeTime: 15,
	})
	if err := json.Unmarshal([]byte(third), &result); err != nil {
		t.Fatalf("Failed to parse subsequent IO stats: %v", err)
	}
	if result["read"]["bytes"] != 10 || result["read"]["count"] != 2 || result["read"]["time"] != 3 {
		t.Errorf("subsequent read delta = %v, want bytes=10 count=2 time=3", result["read"])
	}
	if result["write"]["bytes"] != 30 || result["write"]["count"] != 4 || result["write"]["time"] != 3 {
		t.Errorf("subsequent write delta = %v, want bytes=30 count=4 time=3", result["write"])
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

	raw, err := json.Marshal(stat)
	if err != nil {
		t.Fatalf("json.Marshal(GetAggregateStat()) failed: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(stat) failed: %v", err)
	}
	for _, key := range requiredKeys {
		if _, ok := decoded[key].(map[string]interface{}); !ok {
			t.Errorf("stat[%q] decoded as %T, want nested JSON object (map[string]interface{})", key, decoded[key])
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

func TestFormatThroughput(t *testing.T) {
	const gb = uint64(1024 * 1024 * 1024)
	tests := []struct {
		name string
		rx   uint64
		tx   uint64
		want string
	}{
		{"gb", 10 * gb, 20 * gb, "↓10.00 GB / ↑20.00 GB"},
		{"rx_over_1tb_tx_gb", 2048 * gb, 512 * gb, "↓2.00 TB / ↑512.00 GB"},
		{"rx_gb_tx_over_1tb", 512 * gb, 2048 * gb, "↓512.00 GB / ↑2.00 TB"},
		{"both_over_1tb", 2048 * gb, 3072 * gb, "↓2.00 TB / ↑3.00 TB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatThroughput(tt.rx, tt.tx); got != tt.want {
				t.Errorf("formatThroughput(%d, %d) = %q, want %q", tt.rx, tt.tx, got, tt.want)
			}
		})
	}
}

func TestMonitor_NetDelta(t *testing.T) {
	m := NewMonitor()
	first := m.netDelta(net.IOCountersStat{BytesRecv: 100, PacketsRecv: 10, BytesSent: 200, PacketsSent: 20})
	var result map[string]map[string]uint64
	if err := json.Unmarshal([]byte(first), &result); err != nil {
		t.Fatalf("unmarshal first netDelta: %v", err)
	}
	if result["RX"]["bytes"] != 0 || result["RX"]["packets"] != 0 || result["TX"]["bytes"] != 0 || result["TX"]["packets"] != 0 {
		t.Errorf("first netDelta = %v, want all zeros", result)
	}

	second := m.netDelta(net.IOCountersStat{BytesRecv: 150, PacketsRecv: 14, BytesSent: 260, PacketsSent: 25})
	if err := json.Unmarshal([]byte(second), &result); err != nil {
		t.Fatalf("unmarshal second netDelta: %v", err)
	}
	if result["RX"]["bytes"] != 50 || result["RX"]["packets"] != 4 {
		t.Errorf("RX = %v, want bytes=50 packets=4", result["RX"])
	}
	if result["TX"]["bytes"] != 60 || result["TX"]["packets"] != 5 {
		t.Errorf("TX = %v, want bytes=60 packets=5", result["TX"])
	}

	// Simulate counter reset (current < previous).
	reset := m.netDelta(net.IOCountersStat{BytesRecv: 12, PacketsRecv: 2, BytesSent: 34, PacketsSent: 3})
	if err := json.Unmarshal([]byte(reset), &result); err != nil {
		t.Fatalf("unmarshal reset netDelta: %v", err)
	}
	if result["RX"]["bytes"] != 12 || result["RX"]["packets"] != 2 {
		t.Errorf("reset RX = %v, want bytes=12 packets=2", result["RX"])
	}
	if result["TX"]["bytes"] != 34 || result["TX"]["packets"] != 3 {
		t.Errorf("reset TX = %v, want bytes=34 packets=3", result["TX"])
	}
}

func TestShouldExcludePartition(t *testing.T) {
	excludeOpts := parseCSV("ro")
	excludeFS := parseCSV("tmpfs,overlay")
	excludePaths := parseCSV("/run,/sys,/boot,/dev,/proc")

	tests := []struct {
		name      string
		partition disk.PartitionStat
		want      bool
	}{
		{
			name: "root_on_dev_sda1_not_excluded",
			partition: disk.PartitionStat{
				Device:     "/dev/sda1",
				Mountpoint: "/",
				Fstype:     "ext4",
				Opts:       []string{"rw"},
			},
			want: false,
		},
		{
			name: "dev_mount_excluded",
			partition: disk.PartitionStat{
				Device:     "udev",
				Mountpoint: "/dev",
				Fstype:     "devtmpfs",
				Opts:       []string{"rw"},
			},
			want: true,
		},
		{
			name: "nested_mount_prefix_excluded",
			partition: disk.PartitionStat{
				Device:     "tmpfs",
				Mountpoint: "/run/user/1000",
				Fstype:     "ext4",
				Opts:       []string{"rw"},
			},
			want: true,
		},
		{
			name: "device_exact_match_excluded",
			partition: disk.PartitionStat{
				Device:     "/dev",
				Mountpoint: "/custom",
				Fstype:     "ext4",
				Opts:       []string{"rw"},
			},
			want: true,
		},
		{
			name: "fs_excluded_even_with_empty_opts",
			partition: disk.PartitionStat{
				Device:     "tmpfs",
				Mountpoint: "/mnt/temp",
				Fstype:     "tmpfs",
				Opts:       nil,
			},
			want: true,
		},
		{
			name: "opt_exact_match_excluded",
			partition: disk.PartitionStat{
				Device:     "/dev/sr0",
				Mountpoint: "/mnt/cdrom",
				Fstype:     "iso9660",
				Opts:       []string{"ro"},
			},
			want: true,
		},
		{
			name: "opt_substring_not_excluded",
			partition: disk.PartitionStat{
				Device:     "/dev/sdb1",
				Mountpoint: "/data",
				Fstype:     "ext4",
				Opts:       []string{"relatime", "rw"},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldExcludePartition(tt.partition, excludeOpts, excludeFS, excludePaths); got != tt.want {
				t.Errorf("shouldExcludePartition(%+v) = %v, want %v", tt.partition, got, tt.want)
			}
		})
	}
}

func TestTitleWords(t *testing.T) {
	if got := titleWords("ubuntu linux 24.04"); got != "Ubuntu Linux 24.04" {
		t.Errorf("titleWords = %q, want %q", got, "Ubuntu Linux 24.04")
	}
	if got := titleWords(""); got != "" {
		t.Errorf("titleWords(\"\") = %q, want \"\"", got)
	}
}

func TestMonitor_ConcurrentAggregateAndClose(t *testing.T) {
	m := NewMonitor()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = m.ioDelta(ioCounters{readBytes: uint64(j * 10), writeBytes: uint64(j * 20)})
				_ = m.netDelta(net.IOCountersStat{BytesRecv: uint64(j * 100), BytesSent: uint64(j * 200)})
				if j%5 == 0 {
					m.Close()
				}
			}
		}()
	}
	wg.Wait()
}

func TestMonitor_GetBattery(t *testing.T) {
	m := NewMonitor()
	battery := m.GetBattery()
	if battery == "" {
		t.Fatal("GetBattery() returned empty string")
	}

	var decoded map[string]float64
	if err := json.Unmarshal([]byte(battery), &decoded); err != nil {
		t.Fatalf("GetBattery() returned invalid JSON %q: %v", battery, err)
	}
	if percent, ok := decoded["percent"]; ok {
		if percent < 0 || percent > 100 {
			t.Errorf("battery percent = %v, want [0, 100]", percent)
		}
	}
	t.Logf("Battery: %s", battery)
}

func TestFormatBattery(t *testing.T) {
	tests := []struct {
		name    string
		percent float64
		ok      bool
		want    string
	}{
		{"unavailable", 50, false, "{}"},
		{"normal", 85.5, true, `{"percent":85.5}`},
		{"clamp_low", -5, true, `{"percent":0}`},
		{"clamp_high", 120, true, `{"percent":100}`},
		{"round_two_decimals", 75.126, true, `{"percent":75.13}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatBattery(tt.percent, tt.ok); got != tt.want {
				t.Errorf("formatBattery(%v, %v) = %q, want %q", tt.percent, tt.ok, got, tt.want)
			}
		})
	}
}

func TestReadLinuxBatteryPercent(t *testing.T) {
	writeFiles := func(t *testing.T, base string, files map[string]string) {
		t.Helper()
		for rel, content := range files {
			full := filepath.Join(base, rel)
			if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
				t.Fatalf("mkdir %s: %v", full, err)
			}
			if err := os.WriteFile(full, []byte(content), 0644); err != nil {
				t.Fatalf("write %s: %v", full, err)
			}
		}
	}

	t.Run("missing_dir", func(t *testing.T) {
		if _, ok := readLinuxBatteryPercent(filepath.Join(t.TempDir(), "does-not-exist")); ok {
			t.Fatal("expected ok=false for missing directory")
		}
	})

	t.Run("mains_only", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"AC/type": "Mains\n",
		})
		if _, ok := readLinuxBatteryPercent(dir); ok {
			t.Fatal("expected ok=false when only Mains is present")
		}
	})

	t.Run("skips_device_scope_and_absent_battery", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"hidpp_battery_0/type":     "Battery\n",
			"hidpp_battery_0/scope":    "Device\n",
			"hidpp_battery_0/capacity": "40\n",
			"BAT0/type":                "Battery\n",
			"BAT0/present":             "0\n",
			"BAT0/capacity":            "80\n",
		})
		if _, ok := readLinuxBatteryPercent(dir); ok {
			t.Fatal("expected ok=false when only Device-scoped or absent batteries exist")
		}
	})

	t.Run("capacity_only", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"BAT0/type":     "Battery\n",
			"BAT0/present":  "1\n",
			"BAT0/capacity": "73\n",
		})
		got, ok := readLinuxBatteryPercent(dir)
		if !ok || got != 73 {
			t.Fatalf("got (%v, %v), want (73, true)", got, ok)
		}
	})

	t.Run("charge_now_and_full", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"BAT0/type":        "Battery\n",
			"BAT0/charge_now":  "1500\n",
			"BAT0/charge_full": "3000\n",
		})
		got, ok := readLinuxBatteryPercent(dir)
		if !ok || got != 50 {
			t.Fatalf("got (%v, %v), want (50, true)", got, ok)
		}
	})

	t.Run("dual_battery_energy_weighted", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"BAT0/type":        "Battery\n",
			"BAT0/energy_now":  "1000\n",
			"BAT0/energy_full": "2000\n",
			"BAT1/type":        "Battery\n",
			"BAT1/energy_now":  "5000\n",
			"BAT1/energy_full": "6000\n",
		})
		got, ok := readLinuxBatteryPercent(dir)
		// (1000 + 5000) / (2000 + 6000) * 100 = 75
		if !ok || got != 75 {
			t.Fatalf("got (%v, %v), want (75, true)", got, ok)
		}
	})
}

func TestParseDarwinPmsetBattery(t *testing.T) {
	macbookOutput := "Now drawing from 'AC Power'\n -InternalBattery-0 (id=1234567)\t95%; charging; 0:30 remaining present: true\n"
	got, ok := parseDarwinPmsetBattery(macbookOutput)
	if !ok || got != 95 {
		t.Fatalf("MacBook pmset = (%v, %v), want (95, true)", got, ok)
	}

	desktopOutput := "Now drawing from 'AC Power'\n"
	if _, ok := parseDarwinPmsetBattery(desktopOutput); ok {
		t.Fatal("expected ok=false for desktop pmset output without battery")
	}
}
