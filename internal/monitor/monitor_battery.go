package monitor

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var darwinBatteryPercentPattern = regexp.MustCompile(`(\d+(?:\.\d+)?)%`)

// GetBattery 获取电池电量百分比（兼容 server-monitor 格式：{"percent": 85.5} 或 {}）
func (m *Monitor) GetBattery() string {
	percent, ok := readBatteryPercent()
	return formatBattery(percent, ok)
}

func formatBattery(percent float64, ok bool) string {
	if !ok {
		return "{}"
	}
	if percent < 0 {
		percent = 0
	} else if percent > 100 {
		percent = 100
	}
	percent = math.Round(percent*100) / 100

	data, err := json.Marshal(map[string]float64{
		"percent": percent,
	})
	if err != nil {
		return "{}"
	}
	return string(data)
}

func readLinuxBatteryPercent(powerSupplyDir string) (float64, bool) {
	entries, err := os.ReadDir(powerSupplyDir)
	if err != nil {
		return 0, false
	}

	var (
		totalEnergyNow  float64
		totalEnergyFull float64
		totalChargeNow  float64
		totalChargeFull float64
		capacities      []float64
	)

	for _, entry := range entries {
		dir := filepath.Join(powerSupplyDir, entry.Name())

		supplyType, ok := readTrimmedFile(filepath.Join(dir, "type"))
		if !ok || !strings.EqualFold(supplyType, "Battery") {
			continue
		}

		if scope, ok := readTrimmedFile(filepath.Join(dir, "scope")); ok && strings.EqualFold(scope, "Device") {
			continue
		}

		if present, ok := readTrimmedFile(filepath.Join(dir, "present")); ok && present == "0" {
			continue
		}

		energyNow, hasEnergyNow := readFloatFile(filepath.Join(dir, "energy_now"))
		energyFull, hasEnergyFull := readFloatFile(filepath.Join(dir, "energy_full"))
		if hasEnergyNow && hasEnergyFull && energyNow >= 0 && energyFull > 0 {
			totalEnergyNow += energyNow
			totalEnergyFull += energyFull
			continue
		}

		chargeNow, hasChargeNow := readFloatFile(filepath.Join(dir, "charge_now"))
		chargeFull, hasChargeFull := readFloatFile(filepath.Join(dir, "charge_full"))
		if hasChargeNow && hasChargeFull && chargeNow >= 0 && chargeFull > 0 {
			totalChargeNow += chargeNow
			totalChargeFull += chargeFull
			continue
		}

		if capVal, ok := readFloatFile(filepath.Join(dir, "capacity")); ok && capVal >= 0 && capVal <= 100 {
			capacities = append(capacities, capVal)
		}
	}

	if totalEnergyFull > 0 {
		return totalEnergyNow * 100 / totalEnergyFull, true
	}
	if totalChargeFull > 0 {
		return totalChargeNow * 100 / totalChargeFull, true
	}
	if len(capacities) > 0 {
		var sum float64
		for _, c := range capacities {
			sum += c
		}
		return sum / float64(len(capacities)), true
	}

	return 0, false
}

func readTrimmedFile(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(data)), true
}

func readFloatFile(path string) (float64, bool) {
	raw, ok := readTrimmedFile(path)
	if !ok || raw == "" {
		return 0, false
	}
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}
	return val, true
}

func parseDarwinPmsetBattery(output string) (float64, bool) {
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, "InternalBattery") {
			continue
		}
		match := darwinBatteryPercentPattern.FindStringSubmatch(line)
		if len(match) < 2 {
			continue
		}
		val, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			continue
		}
		return val, true
	}
	return 0, false
}
