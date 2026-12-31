package monitor

import (
	"encoding/json"
	"fmt"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
)

// GetTemperature 获取温度信息
func (m *Monitor) GetTemperature() string {
	// TODO: gopsutil sensors 在某些系统上不支持
	// 使用其他方式获取温度
	return "{}"
}

// GetLoad 获取 CPU 负载
func (m *Monitor) GetLoad() string {
	cpuTimes, err := cpu.Times(false)
	if err != nil || len(cpuTimes) == 0 {
		return "{}"
	}

	if m.cpuFormer == nil {
		m.cpuFormer = cpuTimes
		return "{}"
	}

	prev := m.cpuFormer[0]
	curr := cpuTimes[0]

	total := (curr.User - prev.User) + (curr.System - prev.System) +
		(curr.Idle - prev.Idle) + (curr.Nice - prev.Nice) +
		(curr.Iowait - prev.Iowait) + (curr.Irq - prev.Irq) +
		(curr.Softirq - prev.Softirq) + (curr.Steal - prev.Steal)

	if total == 0 {
		return "{}"
	}

	percentages := map[string]string{
		"user":    fmt.Sprintf("%.2f", ((curr.User-prev.User)/total)*100),
		"system":  fmt.Sprintf("%.2f", ((curr.System-prev.System)/total)*100),
		"idle":    fmt.Sprintf("%.2f", ((curr.Idle-prev.Idle)/total)*100),
		"nice":    fmt.Sprintf("%.2f", ((curr.Nice-prev.Nice)/total)*100),
		"iowait":  fmt.Sprintf("%.2f", ((curr.Iowait-prev.Iowait)/total)*100),
		"irq":     fmt.Sprintf("%.2f", ((curr.Irq-prev.Irq)/total)*100),
		"softirq": fmt.Sprintf("%.2f", ((curr.Softirq-prev.Softirq)/total)*100),
		"steal":   fmt.Sprintf("%.2f", ((curr.Steal-prev.Steal)/total)*100),
	}

	data, _ := json.Marshal(percentages)
	m.cpuFormer = cpuTimes

	return string(data)
}

// GetMemInfo 获取内存信息
func (m *Monitor) GetMemInfo() string {
	memory, err := mem.VirtualMemory()
	if err != nil {
		return "{}"
	}

	swapMemory, err := mem.SwapMemory()
	if err != nil {
		return "{}"
	}

	info := map[string]interface{}{
		"Mem": map[string]interface{}{
			"total":   fmt.Sprintf("%.2f", float32(memory.Total)/1024/1024),
			"used":    fmt.Sprintf("%.2f", float32(memory.Used)/1024/1024),
			"free":    fmt.Sprintf("%.2f", float32(memory.Free)/1024/1024),
			"percent": fmt.Sprintf("%.2f", memory.UsedPercent),
		},
		"Swap": map[string]interface{}{
			"total":   fmt.Sprintf("%.2f", float32(swapMemory.Total)/1024/1024),
			"used":    fmt.Sprintf("%.2f", float32(swapMemory.Used)/1024/1024),
			"free":    fmt.Sprintf("%.2f", float32(swapMemory.Free)/1024/1024),
			"percent": fmt.Sprintf("%.2f", swapMemory.UsedPercent),
		},
	}

	data, _ := json.Marshal(info)
	return string(data)
}

// GetConnections 获取连接详情
func (m *Monitor) GetConnectionDetail() string {
	tcp, _ := net.Connections("tcp")
	udp, _ := net.Connections("udp")
	return fmt.Sprintf("TCP: %v, UDP: %v", len(tcp), len(udp))
}

// GetLoadAvgDetail 获取详细负载
func (m *Monitor) GetLoadAvgDetail() string {
	loadAvg, err := load.Avg()
	if err != nil {
		return "{}"
	}

	data, _ := json.Marshal(map[string]float64{
		"load1":  loadAvg.Load1,
		"load5":  loadAvg.Load5,
		"load15": loadAvg.Load15,
	})
	return string(data)
}

// Close 清理资源
func (m *Monitor) Close() {
	m.netFormer = nil
	m.ioFormer = nil
	m.cpuFormer = nil
}

// GetAggregateStat 获取聚合统计信息
func (m *Monitor) GetAggregateStat() map[string]interface{} {
	return map[string]interface{}{
		"Battery": "{}",
		"Disk":    m.GetDiskInfo(m.diskOptsExclude, m.diskFSExclude, m.diskExclude),
		"Fan":     "{}",
		"IO":      m.GetIO(),
		"Load":    m.GetLoad(),
		"Memory":  m.GetMemInfo(),
		"Network": m.GetNetwork(),
		"Ping":    "{}",
		"Thermal": m.GetTemperature(),
	}
}
