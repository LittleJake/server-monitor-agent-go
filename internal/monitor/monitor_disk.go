package monitor

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/net"
)

// GetDiskInfo 获取磁盘信息
func (m *Monitor) GetDiskInfo(exclude, excludeFS, excludeDisk string) string {
	partitions, err := disk.Partitions(false)
	if err != nil {
		return "{}"
	}

	disks := make(map[string]interface{})

	for _, partition := range partitions {
		if excludeDisk != "" && strings.Contains(strings.ToLower(excludeDisk), strings.ToLower(partition.Device)) {
			continue
		}

		continueFlag := false
		for _, opts := range partition.Opts {
			if strings.Contains(strings.ToLower(exclude), strings.ToLower(opts)) ||
				strings.Contains(strings.ToLower(excludeFS), strings.ToLower(partition.Fstype)) {
				continueFlag = true
				break
			}
		}
		if continueFlag {
			continue
		}

		usage, err := disk.Usage(partition.Mountpoint)
		if err != nil {
			continue
		}

		diskInfo := map[string]interface{}{
			"total":   fmt.Sprintf("%.2f", float32(usage.Total)/1024/1024),
			"used":    fmt.Sprintf("%.2f", float32(usage.Used)/1024/1024),
			"free":    fmt.Sprintf("%.2f", float32(usage.Free)/1024/1024),
			"percent": fmt.Sprintf("%.2f", usage.UsedPercent),
		}
		disks[partition.Mountpoint] = diskInfo
	}

	data, _ := json.Marshal(disks)
	return string(data)
}

// GetIO 获取 IO 统计
func (m *Monitor) GetIO() string {
	counters, err := disk.IOCounters()
	if err != nil {
		return "{}"
	}

	var readBytes, writeBytes uint64
	for _, counter := range counters {
		readBytes += counter.ReadBytes
		writeBytes += counter.WriteBytes
	}

	return m.ioDelta(readBytes, writeBytes)
}

func (m *Monitor) ioDelta(readBytes, writeBytes uint64) string {
	if m.ioFormer == nil {
		m.ioFormer = &ioCounters{readBytes: readBytes, writeBytes: writeBytes}
		return "{}"
	}

	delta := func(current, previous uint64) uint64 {
		if current < previous {
			return current
		}
		return current - previous
	}
	result := map[string]interface{}{
		"read":  map[string]interface{}{"bytes": delta(readBytes, m.ioFormer.readBytes)},
		"write": map[string]interface{}{"bytes": delta(writeBytes, m.ioFormer.writeBytes)},
	}
	m.ioFormer = &ioCounters{readBytes: readBytes, writeBytes: writeBytes}

	data, _ := json.Marshal(result)
	return string(data)
}

// GetNetwork 获取网络统计
func (m *Monitor) GetNetwork() string {
	counters, err := net.IOCounters(true)
	if err != nil || len(counters) == 0 {
		return "{}"
	}

	if m.netFormer == nil {
		m.netFormer = counters
		return "{}"
	}

	result := map[string]interface{}{
		"RX": map[string]interface{}{
			"bytes":   counters[0].BytesRecv - m.netFormer[0].BytesRecv,
			"packets": counters[0].PacketsRecv - m.netFormer[0].PacketsRecv,
		},
		"TX": map[string]interface{}{
			"bytes":   counters[0].BytesSent - m.netFormer[0].BytesSent,
			"packets": counters[0].PacketsSent - m.netFormer[0].PacketsSent,
		},
	}

	m.netFormer = counters

	data, _ := json.Marshal(result)
	return string(data)
}
