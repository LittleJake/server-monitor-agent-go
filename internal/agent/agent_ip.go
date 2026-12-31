package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const maxIPResponseBytes = 64 * 1024

// fetchIPInfo 获取 IP 和地理位置信息
func (a *Agent) fetchIPInfo() error {
	var (
		ipv4       string
		ipv6       string
		countryErr error
		wg         sync.WaitGroup
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		ipv4 = a.fetchIP(a.ctx, a.config.IPv4API)
	}()
	go func() {
		defer wg.Done()
		ipv6 = a.fetchIP(a.ctx, a.config.IPv6API)
	}()
	go func() {
		defer wg.Done()
		countryErr = a.fetchCountry(a.ctx)
	}()
	wg.Wait()

	a.ipv4 = ipv4
	a.ipv6 = ipv6

	return countryErr
}

func (a *Agent) fetchIP(ctx context.Context, apiURL string) string {
	if apiURL == "" || ctx.Err() != nil {
		return ""
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return ""
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return ""
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIPResponseBytes))
	resp.Body.Close()
	if err != nil {
		return ""
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return ""
	}

	ip := strings.TrimSpace(string(body))
	if net.ParseIP(ip) == nil {
		return ""
	}
	return ip
}

func (a *Agent) fetchCountry(ctx context.Context) error {
	var errs []string
	for _, url := range a.config.IPInfoAPIs {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: build request failed: %v", url, err))
			continue
		}

		resp, err := a.httpClient.Do(req)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: request error: %v", url, err))
			continue
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, maxIPResponseBytes))
		resp.Body.Close()
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: read body error: %v", url, err))
			continue
		}

		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			errs = append(errs, fmt.Sprintf("%s: HTTP %d", url, resp.StatusCode))
			continue
		}

		var country map[string]interface{}
		if err := json.Unmarshal(body, &country); err != nil {
			errs = append(errs, fmt.Sprintf("%s: invalid json: %v", url, err))
			continue
		}

		countryName, countryCode := parseCountryFields(country)
		if countryName == "" && countryCode == "" {
			errs = append(errs, fmt.Sprintf("%s: missing country info", url))
			continue
		}
		if countryName == "" {
			countryName = "Unknown"
		}
		if countryCode == "" {
			countryCode = "Unknown"
		}

		// 处理特殊地区
		if strings.Contains(countryName, "Hong Kong") || strings.Contains(countryName, "Macau") {
			countryName = countryName + ", SAR"
		} else if strings.Contains(countryName, "Taiwan") {
			countryName = countryName + " Province"
			countryCode = "CN"
		}

		a.setCountry(countryName, countryCode)
		return nil
	}

	if len(errs) == 0 {
		return fmt.Errorf("failed to fetch country info: no IP info APIs configured")
	}
	return fmt.Errorf("failed to fetch country info: %s", strings.Join(errs, "; "))
}

func parseCountryFields(country map[string]interface{}) (string, string) {
	if success, ok := country["success"].(bool); ok && !success {
		return "", ""
	}

	countryCode := firstNonEmptyString(country["country_code"], country["countryCode"])
	countryName := firstNonEmptyString(country["country_name"])

	if countryCode == "" {
		c := firstNonEmptyString(country["country"])
		if isCountryCode(c) {
			countryCode = strings.ToUpper(c)
			if countryName == "" {
				countryName = firstNonEmptyString(country["name"])
			}
		} else if countryName == "" {
			countryName = c
		}
	} else if countryName == "" {
		countryName = firstNonEmptyString(country["country"], country["name"])
	}

	return countryName, countryCode
}

func isCountryCode(s string) bool {
	if len(s) != 2 {
		return false
	}
	for i := 0; i < 2; i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func (a *Agent) setCountry(name, code string) {
	a.countryMu.Lock()
	defer a.countryMu.Unlock()
	a.country = map[string]string{
		"country_name": name,
		"country_code": code,
	}
}

func (a *Agent) getCountry() (string, string) {
	a.countryMu.RLock()
	defer a.countryMu.RUnlock()
	return a.country["country_name"], a.country["country_code"]
}

func (a *Agent) hasCountry() bool {
	name, code := a.getCountry()
	return (name != "" && !strings.EqualFold(name, "Unknown")) ||
		(code != "" && !strings.EqualFold(code, "Unknown"))
}

func (a *Agent) retryFetchCountry(ctx context.Context) {
	if a.hasCountry() {
		return
	}

	interval := a.countryRetryInterval
	if interval <= 0 {
		interval = defaultCountryRetryInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := a.fetchCountry(ctx); err != nil {
				if ctx.Err() != nil {
					return
				}
				a.logger.Error(fmt.Sprintf("Failed to fetch country info, will retry in %s: %v", interval, err))
				continue
			}

			countryName, countryCode := a.getCountry()
			a.logger.Info(fmt.Sprintf("Fetched country info: %s (%s)", countryName, countryCode))
			return
		}
	}
}

func firstNonEmptyString(vals ...any) string {
	for _, v := range vals {
		if s, ok := v.(string); ok {
			s = strings.TrimSpace(s)
			if s != "" && !strings.EqualFold(s, "Unknown") {
				return s
			}
		}
	}
	return ""
}

func (a *Agent) closeResources() {
	a.closeOnce.Do(func() {
		if a.monitor != nil {
			a.monitor.Close()
		}
		if a.httpClient != nil {
			a.httpClient.CloseIdleConnections()
		}
		a.logger.Info("Agent stopped")
	})
}

// Shutdown 优雅关闭
func (a *Agent) Shutdown() {
	a.cancel()
	a.closeResources()
}
