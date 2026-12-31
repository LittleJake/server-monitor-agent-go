//go:build darwin

package monitor

import (
	"context"
	"os/exec"
	"time"
)

func readBatteryPercent() (float64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "pmset", "-g", "batt").Output()
	if err != nil {
		return 0, false
	}
	return parseDarwinPmsetBattery(string(out))
}
