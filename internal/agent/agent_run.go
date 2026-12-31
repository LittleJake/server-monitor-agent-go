package agent

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/LittleJake/server-monitor-agent-go/internal/reporter"
)

// createReporter 创建数据上报器
func (a *Agent) createReporter() (reporter.Reporter, error) {
	switch a.config.ReportMode {
	case "redis":
		redisCfg := &reporter.RedisConfig{
			Host:           a.config.RedisHost,
			Port:           a.config.RedisPort,
			Password:       a.config.RedisPassword,
			IP:             a.ipv4,
			SSL:            a.config.SSL,
			RetentionTime:  a.config.RetentionTime,
			AliveCheckTime: a.config.AliveCheckTime,
			SocketTimeout:  a.config.SocketTimeout,
		}
		return reporter.NewRedisReporter(redisCfg, a.uuid)
	case "http":
		httpCfg := &reporter.HTTPConfig{
			ServerURL:   a.config.ServerURL,
			ServerToken: a.config.ServerToken,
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

			timer := time.NewTimer(time.Duration(a.config.ReportTime) * time.Second)
			select {
			case <-a.ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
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
	return map[string]interface{}{
		"Connection":     a.monitor.GetConnections(),
		"Country":        a.country["country_name"],
		"Country Code":   a.country["country_code"],
		"CPU":            a.monitor.GetCPUInfo(),
		"IPV4":           a.replaceString(a.ipv4, `\d+\.\d+\.\d+`, "*.*.*"),
		"IPV6":           a.replaceString(a.ipv6, `[a-fA-F0-9:]+`, "*"),
		"Load Average":   a.monitor.GetLoadAvg(),
		"Process":        a.monitor.GetProcessNum(),
		"System Version": a.monitor.GetSysVersion(),
		"Throughput":     a.monitor.GetThroughput(),
		"Update Time":    time.Now().Unix(),
		"Uptime":         a.monitor.GetUptime(),
		"Agent Version":  a.version,
	}
}

func (a *Agent) replaceString(input, pattern, replacement string) string {
	re := regexp.MustCompile(pattern)
	return re.ReplaceAllString(input, replacement)
}
