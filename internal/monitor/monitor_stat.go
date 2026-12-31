package monitor

import (
	"encoding/json"
	"fmt"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/sensors"
)

// GetTemperature 获取温度信息
func (m *Monitor) GetTemperature() string {
	info, err := sensors.SensorsTemperatures()
	if err != nil {
		return "{}"
	}

	temperature := make(map[string]float64, len(info))
	for _, sensor := range info {
		temperature[sensor.SensorKey] = sensor.Temperature
	}

	data, err := json.Marshal(temperature)
	if err != nil {
		return "{}"
	}
	return string(data)
}

// GetLoad 获取 CPU 负载
func (m *Monitor) GetLoad() string {
	cpuTimes, err := cpu.Times(false)
	if err != nil || len(cpuTimes) == 0 {
		return "{}"
	}

	m.mu.Lock()
	if len(m.cpuFormer) == 0 {
		m.cpuFormer = cpuTimes
		m.mu.Unlock()
		return "{}"
	}

	prev := m.cpuFormer[0]
	curr := cpuTimes[0]
	m.cpuFormer = cpuTimes
	m.mu.Unlock()

	total := (curr.User - prev.User) + (curr.System - prev.System) +
		(curr.Idle - prev.Idle) + (curr.Nice - prev.Nice) +
		(curr.Iowait - prev.Iowait) + (curr.Irq - prev.Irq) +
		(curr.Softirq - prev.Softirq) + (curr.Steal - prev.Steal) +
		(curr.Guest - prev.Guest) + (curr.GuestNice - prev.GuestNice)

	if total <= 0 {
		return "{}"
	}

	percentages := map[string]string{
		"user":       fmt.Sprintf("%.2f", ((curr.User-prev.User)/total)*100),
		"system":     fmt.Sprintf("%.2f", ((curr.System-prev.System)/total)*100),
		"idle":       fmt.Sprintf("%.2f", ((curr.Idle-prev.Idle)/total)*100),
		"nice":       fmt.Sprintf("%.2f", ((curr.Nice-prev.Nice)/total)*100),
		"iowait":     fmt.Sprintf("%.2f", ((curr.Iowait-prev.Iowait)/total)*100),
		"irq":        fmt.Sprintf("%.2f", ((curr.Irq-prev.Irq)/total)*100),
		"softirq":    fmt.Sprintf("%.2f", ((curr.Softirq-prev.Softirq)/total)*100),
		"steal":      fmt.Sprintf("%.2f", ((curr.Steal-prev.Steal)/total)*100),
		"guest":      fmt.Sprintf("%.2f", ((curr.Guest-prev.Guest)/total)*100),
		"guest_nice": fmt.Sprintf("%.2f", ((curr.GuestNice-prev.GuestNice)/total)*100),
	}

	data, _ := json.Marshal(percentages)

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
			"total":   fmt.Sprintf("%.2f", float64(memory.Total)/1024/1024),
			"used":    fmt.Sprintf("%.2f", float64(memory.Used)/1024/1024),
			"free":    fmt.Sprintf("%.2f", float64(memory.Free)/1024/1024),
			"percent": fmt.Sprintf("%.2f", memory.UsedPercent),
		},
		"Swap": map[string]interface{}{
			"total":   fmt.Sprintf("%.2f", float64(swapMemory.Total)/1024/1024),
			"used":    fmt.Sprintf("%.2f", float64(swapMemory.Used)/1024/1024),
			"free":    fmt.Sprintf("%.2f", float64(swapMemory.Free)/1024/1024),
			"percent": fmt.Sprintf("%.2f", swapMemory.UsedPercent),
		},
	}

	data, _ := json.Marshal(info)
	return string(data)
}

// Close 清理资源
func (m *Monitor) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.netFormer = nil
	m.ioFormer = nil
	m.cpuFormer = nil
}

// GetAggregateStat 获取聚合统计信息
func (m *Monitor) GetAggregateStat() map[string]interface{} {
	return map[string]interface{}{
		"Battery": json.RawMessage(m.GetBattery()),
		"Disk":    json.RawMessage(m.GetDiskInfo(m.diskOptsExclude, m.diskFSExclude, m.diskExclude)),
		"Fan":     json.RawMessage("{}"),
		"IO":      json.RawMessage(m.GetIO()),
		"Load":    json.RawMessage(m.GetLoad()),
		"Memory":  json.RawMessage(m.GetMemInfo()),
		"Network": json.RawMessage(m.GetNetwork()),
		"Ping":    json.RawMessage("{}"),
		"Thermal": json.RawMessage(m.GetTemperature()),
	}
}
