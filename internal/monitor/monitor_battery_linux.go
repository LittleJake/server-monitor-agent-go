//go:build linux

package monitor

func readBatteryPercent() (float64, bool) {
	return readLinuxBatteryPercent("/sys/class/power_supply")
}
