package logger

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestLogHonorsConfiguredLevel(t *testing.T) {
	tests := []struct {
		configured LogLevel
		message    LogLevel
		wantOutput bool
	}{
		{ERROR, ERROR, true},
		{ERROR, INFO, false},
		{INFO, ERROR, true},
		{INFO, INFO, true},
		{INFO, DEBUG, false},
		{DEBUG, DEBUG, true},
	}

	for _, tt := range tests {
		t.Run(string(tt.configured)+"_"+string(tt.message), func(t *testing.T) {
			var output bytes.Buffer
			logger := &Logger{
				level:  tt.configured,
				logger: log.New(&output, "", 0),
			}

			logger.Log(tt.message, "sample message")

			gotOutput := strings.Contains(output.String(), "sample message")
			if gotOutput != tt.wantOutput {
				t.Errorf("output presence = %v, want %v", gotOutput, tt.wantOutput)
			}
		})
	}
}

func TestSetLevel(t *testing.T) {
	var output bytes.Buffer
	logger := &Logger{
		level:  ERROR,
		logger: log.New(&output, "", 0),
	}

	logger.SetLevel(DEBUG)
	logger.Debug("debug message")

	if !strings.Contains(output.String(), "[DEBUG] debug message") {
		t.Errorf("unexpected log output: %q", output.String())
	}
}
