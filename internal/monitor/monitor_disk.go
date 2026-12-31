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

	excludeOpts := parseCSV(exclude)
	excludeFSList := parseCSV(excludeFS)
	excludePaths := parseCSV(excludeDisk)

	disks := make(map[string]interface{})

	for _, partition := range partitions {
		if shouldExcludePartition(partition, excludeOpts, excludeFSList, excludePaths) {
			continue
		}

		usage, err := disk.Usage(partition.Mountpoint)
		if err != nil {
			continue
		}

		diskInfo := map[string]interface{}{
			"total":   fmt.Sprintf("%.2f", float64(usage.Total)/1024/1024),
			"used":    fmt.Sprintf("%.2f", float64(usage.Used)/1024/1024),
			"free":    fmt.Sprintf("%.2f", float64(usage.Free)/1024/1024),
			"percent": fmt.Sprintf("%.2f", usage.UsedPercent),
		}
		disks[partition.Mountpoint] = diskInfo
	}

	data, _ := json.Marshal(disks)
	return string(data)
}

func parseCSV(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func normalizePath(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	if p != "/" {
		p = strings.TrimRight(p, "/")
	}
	return p
}

func shouldExcludePartition(partition disk.PartitionStat, excludeOpts, excludeFS, excludePaths []string) bool {
	fstype := strings.ToLower(strings.TrimSpace(partition.Fstype))
	for _, fs := range excludeFS {
		if fstype == fs {
			return true
		}
	}

	for _, opt := range partition.Opts {
		optLower := strings.ToLower(strings.TrimSpace(opt))
		for _, excluded := range excludeOpts {
			if optLower == excluded {
				return true
			}
		}
	}

	mountpoint := normalizePath(partition.Mountpoint)
	device := normalizePath(partition.Device)
	for _, rawEntry := range excludePaths {
		entry := normalizePath(rawEntry)
		if entry == "" {
			continue
		}
		if device == entry || mountpoint == entry {
			return true
		}
		if entry != "/" && strings.HasPrefix(mountpoint, entry+"/") {
			return true
		}
	}

	return false
}

func counterDelta(current, previous uint64) uint64 {
	if current < previous {
		return current
	}
	return current - previous
}

// GetIO 获取 IO 统计
func (m *Monitor) GetIO() string {
	counters, err := disk.IOCounters()
	if err != nil {
		return "{}"
	}

	var curr ioCounters
	for _, counter := range counters {
		curr.readBytes += counter.ReadBytes
		curr.readCount += counter.ReadCount
		curr.readTime += counter.ReadTime
		curr.writeBytes += counter.WriteBytes
		curr.writeCount += counter.WriteCount
		curr.writeTime += counter.WriteTime
	}

	return m.ioDelta(curr)
}

func (m *Monitor) ioDelta(curr ioCounters) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	prev := curr
	if m.ioFormer != nil {
		prev = *m.ioFormer
	}
	m.ioFormer = &curr

	result := map[string]interface{}{
		"read": map[string]interface{}{
			"bytes": counterDelta(curr.readBytes, prev.readBytes),
			"count": counterDelta(curr.readCount, prev.readCount),
			"time":  counterDelta(curr.readTime, prev.readTime),
		},
		"write": map[string]interface{}{
			"bytes": counterDelta(curr.writeBytes, prev.writeBytes),
			"count": counterDelta(curr.writeCount, prev.writeCount),
			"time":  counterDelta(curr.writeTime, prev.writeTime),
		},
	}

	data, _ := json.Marshal(result)
	return string(data)
}

// GetNetwork 获取网络统计
func (m *Monitor) GetNetwork() string {
	counters, err := net.IOCounters(false)
	if err != nil || len(counters) == 0 {
		return "{}"
	}

	return m.netDelta(counters[0])
}

func (m *Monitor) netDelta(curr net.IOCountersStat) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	prev := curr
	if len(m.netFormer) > 0 {
		prev = m.netFormer[0]
	}
	m.netFormer = []net.IOCountersStat{curr}

	result := map[string]interface{}{
		"RX": map[string]interface{}{
			"bytes":   counterDelta(curr.BytesRecv, prev.BytesRecv),
			"packets": counterDelta(curr.PacketsRecv, prev.PacketsRecv),
		},
		"TX": map[string]interface{}{
			"bytes":   counterDelta(curr.BytesSent, prev.BytesSent),
			"packets": counterDelta(curr.PacketsSent, prev.PacketsSent),
		},
	}

	data, _ := json.Marshal(result)
	return string(data)
}
