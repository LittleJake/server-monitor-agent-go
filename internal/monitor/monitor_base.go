package monitor

import (
	"fmt"
	"strings"
	"sync"
	"unicode"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// Monitor 监控器结构体（消除全局变量）
type Monitor struct {
	mu              sync.Mutex
	netFormer       []net.IOCountersStat
	ioFormer        *ioCounters
	cpuFormer       []cpu.TimesStat
	diskOptsExclude string
	diskFSExclude   string
	diskExclude     string
}

type ioCounters struct {
	readBytes  uint64
	readCount  uint64
	readTime   uint64
	writeBytes uint64
	writeCount uint64
	writeTime  uint64
}

// NewMonitor 创建新的监控器实例
func NewMonitor() *Monitor {
	return &Monitor{}
}

func (m *Monitor) SetDiskExclusions(opts, fs, device string) {
	m.diskOptsExclude = opts
	m.diskFSExclude = fs
	m.diskExclude = device
}

// GetThroughput 获取网络吞吐量
func (m *Monitor) GetThroughput() string {
	counters, err := net.IOCounters(false)
	if err != nil || len(counters) == 0 {
		return "↓0.00 GB / ↑0.00 GB"
	}

	return formatThroughput(counters[0].BytesRecv, counters[0].BytesSent)
}

func formatThroughput(bytesRecv, bytesSent uint64) string {
	const gb = 1024 * 1024 * 1024
	rx := float64(bytesRecv) / gb
	tx := float64(bytesSent) / gb

	rxStr := fmt.Sprintf("↓%.2f GB", rx)
	if rx > 1024 {
		rxStr = fmt.Sprintf("↓%.2f TB", rx/1024)
	}
	txStr := fmt.Sprintf("↑%.2f GB", tx)
	if tx > 1024 {
		txStr = fmt.Sprintf("↑%.2f TB", tx/1024)
	}
	return rxStr + " / " + txStr
}

// GetProcessNum 获取进程数量
func (m *Monitor) GetProcessNum() string {
	processes, err := process.Processes()
	if err != nil {
		return "0"
	}
	return fmt.Sprintf("%v", len(processes))
}

// GetCPUInfo 获取 CPU 信息
func (m *Monitor) GetCPUInfo() string {
	info, err := cpu.Info()
	if err != nil || len(info) == 0 {
		return "Unknown CPU"
	}
	return fmt.Sprintf("%dx %s", info[0].Cores, info[0].ModelName)
}

// GetUptime 获取运行时间
func (m *Monitor) GetUptime() string {
	uptime, err := host.Uptime()
	if err != nil {
		return "0 Days 00:00:00"
	}

	days := uptime / 86400
	hours := (uptime % 86400) / 3600
	minutes := (uptime % 3600) / 60
	seconds := uptime % 60

	return fmt.Sprintf("%d Days %02d:%02d:%02d", days, hours, minutes, seconds)
}

// GetConnections 获取连接数
func (m *Monitor) GetConnections() string {
	tcp, err := net.Connections("tcp")
	if err != nil {
		tcp = []net.ConnectionStat{}
	}
	udp, _ := net.Connections("udp")
	return fmt.Sprintf("TCP: %v, UDP: %v", len(tcp), len(udp))
}

// GetSysVersion 获取系统版本
func (m *Monitor) GetSysVersion() string {
	info, err := host.Info()
	if err != nil {
		return "Unknown System"
	}

	platform := info.Platform
	if platform == "" {
		platform = info.OS
	}

	return fmt.Sprintf("%s %s", titleWords(platform), titleWords(info.PlatformVersion))
}

func titleWords(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	startOfWord := true
	for _, r := range s {
		if unicode.IsSpace(r) {
			startOfWord = true
			b.WriteRune(r)
			continue
		}
		if startOfWord {
			b.WriteRune(unicode.ToTitle(r))
			startOfWord = false
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// GetLoadAvg 获取平均负载
func (m *Monitor) GetLoadAvg() string {
	loadAvg, err := load.Avg()
	if err != nil {
		return "0.00, 0.00, 0.00"
	}
	return fmt.Sprintf("%.2f, %.2f, %.2f", loadAvg.Load1, loadAvg.Load5, loadAvg.Load15)
}
