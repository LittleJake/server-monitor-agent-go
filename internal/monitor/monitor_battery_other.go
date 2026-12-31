//go:build !windows && !linux && !darwin

package monitor

func readBatteryPercent() (float64, bool) {
	return 0, false
}
