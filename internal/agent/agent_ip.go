package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// fetchIPInfo 获取 IP 和地理位置信息
func (a *Agent) fetchIPInfo() error {
	a.ipv4 = a.fetchIP(a.config.IPv4API)
	a.ipv6 = a.fetchIP(a.config.IPv6API)

	if err := a.fetchCountry(); err != nil {
		return err
	}

	return nil
}

func (a *Agent) fetchIP(apiURL string) string {
	resp, err := a.httpClient.Get(apiURL)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	return strings.TrimSpace(string(body))
}

func (a *Agent) fetchCountry() error {
	for _, url := range a.config.IPInfoAPIs {
		resp, err := a.httpClient.Get(url)
		if err != nil {
			continue
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			continue
		}

		var country map[string]interface{}
		if err := json.Unmarshal(body, &country); err != nil {
			continue
		}

		countryName := firstNonEmpty("Unknown", country["country_name"], country["country"]).(string)
		countryCode := firstNonEmpty("Unknown", country["country_code"], country["countryCode"]).(string)

		// 处理特殊地区
		if strings.Contains(countryName, "Hong Kong") || strings.Contains(countryName, "Macau") {
			countryName = countryName + ", SAR"
		} else if strings.Contains(countryName, "Taiwan") {
			countryName = countryName + " Province"
			countryCode = "CN"
		}

		a.country = map[string]string{
			"country_name": countryName,
			"country_code": countryCode,
		}
		return nil
	}

	return fmt.Errorf("failed to fetch country info")
}

func firstNonEmpty(def any, vals ...any) any {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return def
}

// Shutdown 优雅关闭
func (a *Agent) Shutdown() {
	a.cancel()
	if a.monitor != nil {
		a.monitor.Close()
	}
	if a.httpClient != nil {
		a.httpClient.CloseIdleConnections()
	}
	a.logger.Info("Agent stopped")
}
