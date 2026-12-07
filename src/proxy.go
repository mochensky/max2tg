package src

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

func BuildSOCKS5Dialer(cfg *ProxyConfig) (proxy.Dialer, error) {
	if cfg == nil {
		return proxy.Direct, nil
	}

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)

	var auth *proxy.Auth
	if cfg.Username != "" || cfg.Password != "" {
		auth = &proxy.Auth{
			User:     cfg.Username,
			Password: cfg.Password,
		}
	}

	dialer, err := proxy.SOCKS5("tcp", addr, auth, proxy.Direct)
	if err != nil {
		return nil, fmt.Errorf("failed to create SOCKS5 dialer for %s: %w", addr, err)
	}
	return dialer, nil
}

func buildRemoteDNSDialer(proxyCfg *ProxyConfig) (func(ctx context.Context, network, addr string) (net.Conn, error), error) {
	addr := fmt.Sprintf("%s:%d", proxyCfg.Host, proxyCfg.Port)

	var auth *proxy.Auth
	if proxyCfg.Username != "" || proxyCfg.Password != "" {
		auth = &proxy.Auth{
			User:     proxyCfg.Username,
			Password: proxyCfg.Password,
		}
	}

	contextDialer, err := proxy.SOCKS5("tcp", addr, auth, proxy.Direct)
	if err != nil {
		return nil, fmt.Errorf("failed to create SOCKS5 dialer for %s: %w", addr, err)
	}

	cd, ok := contextDialer.(proxy.ContextDialer)
	if !ok {
		return func(ctx context.Context, network, addr string) (net.Conn, error) {
			return contextDialer.Dial(network, addr)
		}, nil
	}

	return cd.DialContext, nil
}

func BuildHTTPClientWithProxy(proxyCfg *ProxyConfig, timeout time.Duration) (*http.Client, error) {
	if proxyCfg == nil {
		return &http.Client{Timeout: timeout}, nil
	}

	dialContext, err := buildRemoteDNSDialer(proxyCfg)
	if err != nil {
		return nil, err
	}

	transport := &http.Transport{
		DialContext: dialContext,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}, nil
}

func BuildHTTPTransportWithProxy(cfg *ProxyConfig) (*http.Transport, error) {
	if cfg == nil {
		return &http.Transport{}, nil
	}

	dialContext, err := buildRemoteDNSDialer(cfg)
	if err != nil {
		return nil, err
	}

	return &http.Transport{
		DialContext: dialContext,
	}, nil
}

func buildProxyURL(cfg *ProxyConfig) *url.URL {
	if cfg == nil {
		return nil
	}
	u := &url.URL{
		Scheme: "socks5",
		Host:   fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
	}
	if cfg.Username != "" {
		u.User = url.UserPassword(cfg.Username, cfg.Password)
	}
	return u
}

func ParseProxy(value string) (*ProxyConfig, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if !strings.Contains(value, "://") {
		value = "socks5://" + value
	}
	u, err := url.Parse(value)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy %q: %w", value, err)
	}
	if u.Scheme != "socks5" && u.Scheme != "socks5h" {
		return nil, fmt.Errorf("unsupported proxy type %q, only socks5 is supported", u.Scheme)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("invalid proxy address %q, expected socks5://user:password@host:port", u.Host)
	}
	cfg := &ProxyConfig{Host: u.Hostname(), Port: port}
	if u.User != nil {
		cfg.Username = u.User.Username()
		cfg.Password, _ = u.User.Password()
	}
	return cfg, nil
}

func GetMaxProxy(cfg *Config) *ProxyConfig {
	return cfg.MaxProxy
}

func GetTelegramProxy(cfg *Config) *ProxyConfig {
	return cfg.TelegramProxy
}
