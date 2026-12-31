package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/LittleJake/server-monitor-agent-go/internal/config"
	"github.com/LittleJake/server-monitor-agent-go/internal/logger"
	"github.com/LittleJake/server-monitor-agent-go/internal/monitor"
	"github.com/LittleJake/server-monitor-agent-go/internal/utils"
)

// Agent 服务器监控代理
type Agent struct {
	config     *config.Config
	logger     *logger.Logger
	monitor    *monitor.Monitor
	uuid       string
	version    string
	country    map[string]string
	ipv4       string
	ipv6       string
	httpClient *http.Client
	tlsConfig  *tls.Config
	ctx        context.Context
	cancel     context.CancelFunc
}

// NewAgent 创建新的 Agent 实例
func NewAgent(cfg *config.Config) (*Agent, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config must not be nil")
	}

	ctx, cancel := context.WithCancel(context.Background())

	// 加载 TLS 配置
	certPool, err := x509.SystemCertPool()
	if err != nil {
		certPool = nil
	}

	execDir := cfg.ExecDir
	if execDir == "" {
		execPath, err := os.Executable()
		if err != nil {
			cancel()
			return nil, fmt.Errorf("failed to get executable path: %w", err)
		}
		execDir = filepath.Dir(execPath)
	}
	uuidDir := cfg.ExecDir
	if uuidDir == "" {
		uuidDir = execDir
	}

	caCertPath := filepath.Join(execDir, "cacert.pem")
	caCerts, err := os.ReadFile(caCertPath)
	if err == nil {
		if certPool == nil {
			certPool = x509.NewCertPool()
		}
		if !certPool.AppendCertsFromPEM(caCerts) {
			cancel()
			return nil, fmt.Errorf("failed to parse CA certificates from %s", caCertPath)
		}
	} else if !os.IsNotExist(err) {
		cancel()
		return nil, fmt.Errorf("failed to read CA certificates from %s: %w", caCertPath, err)
	}

	tlsConfig := &tls.Config{RootCAs: certPool}

	// 创建 HTTP 客户端
	httpClient := &http.Client{
		Timeout: time.Duration(cfg.SocketTimeout) * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
			DialContext: (&net.Dialer{
				Timeout:   15 * time.Second,
				KeepAlive: 15 * time.Second,
				Resolver:  newResolver(),
			}).DialContext,
		},
	}

	// 加载 UUID
	uuid, err := utils.LoadUUID(uuidDir)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to load UUID: %w", err)
	}

	agent := &Agent{
		config:     cfg,
		logger:     logger.New(logger.LogLevel(cfg.LogLevel)),
		monitor:    monitor.NewMonitor(),
		uuid:       uuid,
		version:    "Alpha-20260817.1-golang",
		country:    make(map[string]string),
		httpClient: httpClient,
		tlsConfig:  tlsConfig,
		ctx:        ctx,
		cancel:     cancel,
	}
	agent.monitor.SetDiskExclusions(cfg.DiskOptsExclude, cfg.DiskFSExclude, cfg.DiskExclude)

	// 获取 IP 和地理位置信息
	if err := agent.fetchIPInfo(); err != nil {
		agent.logger.Error(fmt.Sprintf("Failed to fetch IP info: %v", err))
	}

	return agent, nil
}

func newResolver() *net.Resolver {
	dnsServers := []string{
		"8.8.8.8:53",
		"[2001:4860:4860::8844]:53",
		"1.1.1.1:53",
		"[2606:4700:4700::1111]:53",
	}
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{Timeout: 1500 * time.Millisecond}
			var lastErr error
			for _, dns := range dnsServers {
				conn, err := d.DialContext(ctx, "udp", dns)
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}
