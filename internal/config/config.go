package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config 服务器监控代理配置
type Config struct {
	// 基础配置
	ReportMode    string
	SSL           bool
	SocketTimeout int

	// Redis 配置
	RedisHost     string
	RedisPort     string
	RedisPassword string

	// HTTP 配置
	ServerToken string
	ServerURL   string

	// 监控配置
	DiskExclude     string
	DiskFSExclude   string
	DiskOptsExclude string
	ReportTime      int
	RetentionTime   int
	AliveCheckTime  int

	// 网络配置
	IPv4API string
	IPv6API string

	// IP 信息 API
	IPInfoAPIs []string

	// 日志配置
	LogLevel string

	// 运行时配置
	ReportOnce bool

	// 运行时目录
	ExecDir string
}

// Load 从环境变量和 .env 文件加载配置
func Load() (*Config, error) {
	execPath, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("failed to get executable path: %w", err)
	}
	execDir := filepath.Dir(execPath)

	// 尝试加载 .env 文件
	envPath := filepath.Join(execDir, ".env")
	if err := godotenv.Load(envPath); err != nil {
		if err := godotenv.Load(".env"); err != nil {
			fmt.Printf("Warning: .env file not found, using defaults\n")
		}
	}

	cfg := &Config{ExecDir: execDir}

	// 报告模式
	cfg.ReportMode = getEnv("REPORT_MODE", "redis")
	if cfg.ReportMode != "redis" && cfg.ReportMode != "http" {
		return nil, fmt.Errorf("invalid report mode: %s", cfg.ReportMode)
	}

	// Redis 配置
	cfg.RedisHost = getEnv("HOST", "127.0.0.1")
	cfg.RedisPort = getEnv("PORT", "6379")
	cfg.RedisPassword = getEnv("PASSWORD", "")
	cfg.SSL = getEnvBool("SSL", false)

	// HTTP 配置
	cfg.ServerToken = getEnv("SERVER_TOKEN", "")
	cfg.ServerURL = getEnv("SERVER_URL", "http://127.0.0.1")

	// 磁盘配置
	cfg.DiskExclude = getEnv("DISK_EXCLUDE", "/run,/sys,/boot,/dev,/proc,/gdrive,/var/lib")
	cfg.DiskFSExclude = getEnv("DISK_FS_EXCLUDE", "tmpfs,overlay")
	cfg.DiskOptsExclude = getEnv("DISK_OPTS_EXCLUDE", "ro")

	// 时间配置
	cfg.ReportTime = getEnvInt("REPORT_TIME", 60)
	cfg.RetentionTime = getEnvInt("RETENTION_TIME", 86400)
	cfg.SocketTimeout = getEnvInt("SOCKET_TIMEOUT", 10)
	cfg.AliveCheckTime = getEnvInt("ALIVE_CHECK_TIME", 600)

	// 网络配置
	cfg.IPv4API = getEnv("IPV4_API", "https://4.ident.me/")
	cfg.IPv6API = getEnv("IPV6_API", "https://6.ident.me/")
	cfg.IPInfoAPIs = getEnvCSV("IP_INFO_APIS", []string{
		"https://ipwho.is/",
		"https://get.geojs.io/v1/ip/country.json",
	})

	// 日志配置
	cfg.LogLevel = getEnv("LOG_LEVEL", "INFO")

	// 运行模式
	cfg.ReportOnce = getEnvBool("REPORT_ONCE", false)

	return cfg, nil
}

func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func getEnvBool(key string, defaultValue bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	result, err := strconv.ParseBool(value)
	if err != nil {
		return defaultValue
	}
	return result
}

func getEnvInt(key string, defaultValue int) int {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	result, err := strconv.Atoi(value)
	if err != nil {
		return defaultValue
	}
	return result
}

func getEnvCSV(key string, defaultValue []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultValue
	}
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	if len(result) == 0 {
		return defaultValue
	}
	return result
}
