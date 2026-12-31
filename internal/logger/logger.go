package logger

import (
	"fmt"
	"log"
	"os"
	"sync"
)

// LogLevel 日志级别
type LogLevel string

const (
	ERROR LogLevel = "ERROR"
	INFO  LogLevel = "INFO"
	DEBUG LogLevel = "DEBUG"
)

// Logger 日志记录器
type Logger struct {
	mu     sync.RWMutex
	level  LogLevel
	logger *log.Logger
}

// New 创建新的日志记录器
func New(level LogLevel) *Logger {
	return &Logger{
		level:  level,
		logger: log.New(os.Stdout, "", log.LstdFlags),
	}
}

// SetLevel 设置日志级别
func (l *Logger) SetLevel(level LogLevel) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

func getLevelPriority(level LogLevel) int {
	switch level {
	case ERROR:
		return 0
	case INFO:
		return 1
	case DEBUG:
		return 2
	default:
		return -1
	}
}

// Log 记录日志
func (l *Logger) Log(level LogLevel, message string) {
	l.mu.RLock()
	currentPriority := getLevelPriority(l.level)
	msgPriority := getLevelPriority(level)
	l.mu.RUnlock()

	if msgPriority <= currentPriority {
		l.logger.Output(2, fmt.Sprintf("[%s] %s\n", level, message))
	}
}

// Debug 记录 DEBUG 级别日志
func (l *Logger) Debug(message string) {
	l.Log(DEBUG, message)
}

// Info 记录 INFO 级别日志
func (l *Logger) Info(message string) {
	l.Log(INFO, message)
}

// Error 记录 ERROR 级别日志
func (l *Logger) Error(message string) {
	l.Log(ERROR, message)
}
