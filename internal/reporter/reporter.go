package reporter

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gomodule/redigo/redis"
)

// Reporter 数据上报器接口
type Reporter interface {
	Send(stat, info map[string]interface{}) error
	Close() error
}

// HTTPReporter HTTP 上报器
type HTTPReporter struct {
	config     *HTTPConfig
	httpClient *http.Client
}

type HTTPConfig struct {
	ServerURL   string
	ServerToken string
	UserAgent   string
	Timeout     time.Duration
	TLSConfig   *tls.Config
}

func NewHTTPReporter(cfg *HTTPConfig) *HTTPReporter {
	client := &http.Client{
		Timeout: cfg.Timeout,
		Transport: &http.Transport{
			TLSClientConfig: cfg.TLSConfig,
		},
	}

	return &HTTPReporter{
		config:     cfg,
		httpClient: client,
	}
}

func (r *HTTPReporter) Send(stat, info map[string]interface{}) error {
	jsonStat, err := json.Marshal(stat)
	if err != nil {
		return fmt.Errorf("marshal collection data: %w", err)
	}
	jsonInfo, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("marshal system info: %w", err)
	}

	headers := map[string]string{
		"User-Agent":    r.config.UserAgent,
		"Content-Type":  "application/json",
		"Authorization": r.config.ServerToken,
	}

	baseURL := strings.TrimRight(r.config.ServerURL, "/")
	requests := []struct {
		endpoint string
		body     string
	}{
		{endpoint: "/hash", body: `{"ip": "none"}`},
		{endpoint: "/info", body: string(jsonInfo)},
		{endpoint: "/collection", body: string(jsonStat)},
	}
	for _, request := range requests {
		if _, err := r.doRequest(http.MethodPost, baseURL+request.endpoint, headers, request.body); err != nil {
			return fmt.Errorf("send %s report: %w", request.endpoint, err)
		}
	}

	return nil
}

func (r *HTTPReporter) doRequest(method, url string, headers map[string]string, data string) (string, error) {
	req, err := http.NewRequest(method, url, strings.NewReader(data))
	if err != nil {
		return "", err
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return string(body), fmt.Errorf("unexpected HTTP status %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	return string(body), nil
}

func (r *HTTPReporter) Close() error {
	r.httpClient.CloseIdleConnections()
	return nil
}

// RedisReporter Redis 上报器
type RedisReporter struct {
	config *RedisConfig
	pool   *redis.Pool
	uuid   string
}

type RedisConfig struct {
	Host           string
	Port           string
	Password       string
	IP             string
	SSL            bool
	RetentionTime  int
	AliveCheckTime int
	SocketTimeout  int
}

func NewRedisReporter(cfg *RedisConfig, uuid string) (*RedisReporter, error) {
	pool := &redis.Pool{
		MaxIdle:     3,
		IdleTimeout: 240 * time.Second,
		Dial: func() (redis.Conn, error) {
			dialOpts := []redis.DialOption{
				redis.DialConnectTimeout(time.Duration(cfg.SocketTimeout) * time.Second),
				redis.DialReadTimeout(time.Duration(cfg.SocketTimeout) * time.Second),
				redis.DialWriteTimeout(time.Duration(cfg.SocketTimeout) * time.Second),
			}

			if cfg.Password != "" {
				dialOpts = append(dialOpts, redis.DialPassword(cfg.Password))
			}

			if cfg.SSL {
				dialOpts = append(dialOpts, redis.DialUseTLS(true))
			}

			c, err := redis.Dial("tcp", fmt.Sprintf("%s:%s", cfg.Host, cfg.Port), dialOpts...)
			if err != nil {
				return nil, err
			}

			return c, nil
		},
		TestOnBorrow: func(c redis.Conn, t time.Time) error {
			_, err := c.Do("PING")
			return err
		},
	}

	return &RedisReporter{
		config: cfg,
		pool:   pool,
		uuid:   uuid,
	}, nil
}

func (r *RedisReporter) Send(stat, info map[string]interface{}) error {
	conn := r.pool.Get()
	defer conn.Close()
	if err := conn.Err(); err != nil {
		return fmt.Errorf("get Redis connection: %w", err)
	}

	jsonStat, err := json.Marshal(stat)
	if err != nil {
		return fmt.Errorf("marshal collection data: %w", err)
	}
	ts := time.Now().Unix()

	queue := func(command string, args ...interface{}) error {
		if err := conn.Send(command, args...); err != nil {
			return fmt.Errorf("queue Redis %s command: %w", command, err)
		}
		return nil
	}
	if err := queue("MULTI"); err != nil {
		return err
	}
	if err := queue("HSET", "system_monitor:hashes", r.uuid, r.config.IP); err != nil {
		return err
	}
	for key, value := range info {
		if err := queue("HSET", "system_monitor:info:"+r.uuid, key, value); err != nil {
			return err
		}
	}
	commands := []struct {
		name string
		args []interface{}
	}{
		{"ZADD", []interface{}{"system_monitor:collection:" + r.uuid, ts, string(jsonStat)}},
		{"ZREMRANGEBYSCORE", []interface{}{"system_monitor:collection:" + r.uuid, 0, ts - int64(r.config.RetentionTime)}},
		{"EXPIRE", []interface{}{"system_monitor:hashes", r.config.RetentionTime}},
		{"EXPIRE", []interface{}{"system_monitor:info:" + r.uuid, r.config.RetentionTime}},
		{"EXPIRE", []interface{}{"system_monitor:collection:" + r.uuid, r.config.RetentionTime}},
		{"SETEX", []interface{}{"system_monitor:alive:" + r.uuid, r.config.AliveCheckTime, "1"}},
	}
	for _, command := range commands {
		if err := queue(command.name, command.args...); err != nil {
			return err
		}
	}

	reply, err := conn.Do("EXEC")
	if err != nil {
		return fmt.Errorf("execute Redis transaction: %w", err)
	}
	results, ok := reply.([]interface{})
	if !ok {
		return fmt.Errorf("unexpected Redis transaction response: %T", reply)
	}
	for _, result := range results {
		if redisErr, ok := result.(redis.Error); ok {
			return fmt.Errorf("Redis transaction command failed: %s", redisErr)
		}
	}
	return nil
}

func (r *RedisReporter) Close() error {
	return r.pool.Close()
}

// Factory 创建上报器
type ReporterFactory struct{}

func (f *ReporterFactory) Create(mode string, config interface{}, uuid string) (Reporter, error) {
	switch mode {
	case "http":
		httpCfg, ok := config.(*HTTPConfig)
		if !ok {
			return nil, fmt.Errorf("invalid http config")
		}
		return NewHTTPReporter(httpCfg), nil
	case "redis":
		redisCfg, ok := config.(*RedisConfig)
		if !ok {
			return nil, fmt.Errorf("invalid redis config")
		}
		return NewRedisReporter(redisCfg, uuid)
	default:
		return nil, fmt.Errorf("unknown report mode: %s", mode)
	}
}
