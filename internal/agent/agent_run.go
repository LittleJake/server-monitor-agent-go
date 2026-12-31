package agent

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/LittleJake/server-monitor-agent-go/internal/reporter"
)

const defaultReportInterval = 60 * time.Second

var (
	ipv4MaskPattern = regexp.MustCompile(`\d+\.\d+\.\d+`)
	ipv6MaskPattern = regexp.MustCompile(`[a-fA-F0-9]*:`)
)

// createReporter 创建数据上报器
func (a *Agent) createReporter() (reporter.Reporter, error) {
	switch a.config.ReportMode {
	case "redis":
		redisCfg := &reporter.RedisConfig{
			Host:           a.config.RedisHost,
			Port:           a.config.RedisPort,
			Password:       a.config.RedisPassword,
			IP:             ipOrNone(a.ipv4),
			SSL:            a.config.SSL,
			TLSConfig:      a.tlsConfig,
			RetentionTime:  a.config.RetentionTime,
			AliveCheckTime: a.config.AliveCheckTime,
			SocketTimeout:  a.config.SocketTimeout,
		}
		return reporter.NewRedisReporter(redisCfg, a.uuid)
	case "http":
		httpCfg := &reporter.HTTPConfig{
			ServerURL:   a.config.ServerURL,
			ServerToken: a.config.ServerToken,
			UUID:        a.uuid,
			UserAgent:   a.version + " +https://github.com/LittleJake/server-monitor-agent-go",
			Timeout:     time.Duration(a.config.SocketTimeout) * time.Second,
			TLSConfig:   a.tlsConfig,
		}
		return reporter.NewHTTPReporter(httpCfg), nil
	default:
		return nil, fmt.Errorf("unknown report mode: %s", a.config.ReportMode)
	}
}

// Run 运行代理主循环
func (a *Agent) Run() (runErr error) {
	a.logger.Info("Agent started")

	reporterInst, err := a.createReporter()
	if err != nil {
		return err
	}
	defer func() {
		if err := reporterInst.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close reporter: %w", err))
		}
	}()
	defer a.closeResources()

	if !a.config.ReportOnce && !a.hasCountry() {
		retryCtx, cancelRetry := context.WithCancel(a.ctx)
		var retryWg sync.WaitGroup
		retryWg.Add(1)
		go func() {
			defer retryWg.Done()
			a.retryFetchCountry(retryCtx)
		}()
		defer func() {
			cancelRetry()
			retryWg.Wait()
		}()
	}

	reportInterval := time.Duration(a.config.ReportTime) * time.Second
	if reportInterval <= 0 {
		reportInterval = defaultReportInterval
	}

	for {
		select {
		case <-a.ctx.Done():
			return nil
		default:
			if err := a.report(reporterInst); err != nil {
				a.logger.Error(fmt.Sprintf("Report failed: %v", err))
			}

			if a.config.ReportOnce {
				return nil
			}

			timer := time.NewTimer(reportInterval)
			select {
			case <-a.ctx.Done():
				timer.Stop()
				return nil
			case <-timer.C:
			}
		}
	}
}

// report 执行一次数据上报
func (a *Agent) report(r reporter.Reporter) error {
	a.logger.Info("Start reporting")

	stat := a.monitor.GetAggregateStat()
	info := a.getInfo()

	if err := r.Send(stat, info); err != nil {
		return err
	}

	a.logger.Info("Finish reporting")
	return nil
}

// getInfo 获取系统信息
func (a *Agent) getInfo() map[string]interface{} {
	countryName, countryCode := a.getCountry()
	if countryName == "" {
		countryName = "Unknown"
	}
	if countryCode == "" {
		countryCode = "Unknown"
	}
	ipv4 := "None"
	if a.ipv4 != "" {
		ipv4 = ipv4MaskPattern.ReplaceAllString(a.ipv4, "*.*.*")
	}
	ipv6 := "None"
	if a.ipv6 != "" {
		ipv6 = ipv6MaskPattern.ReplaceAllString(a.ipv6, "*:")
	}

	return map[string]interface{}{
		"Connection":     a.monitor.GetConnections(),
		"Country":        countryName,
		"Country Code":   countryCode,
		"CPU":            a.monitor.GetCPUInfo(),
		"IPV4":           ipv4,
		"IPV6":           ipv6,
		"Load Average":   a.monitor.GetLoadAvg(),
		"Process":        a.monitor.GetProcessNum(),
		"System Version": a.monitor.GetSysVersion(),
		"Throughput":     a.monitor.GetThroughput(),
		"Update Time":    time.Now().Unix(),
		"Uptime":         a.monitor.GetUptime(),
		"Agent Version":  a.version,
	}
}

func ipOrNone(ip string) string {
	if ip == "" {
		return "None"
	}
	return ip
}
