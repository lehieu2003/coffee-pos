// Package config đọc cấu hình của server từ biến môi trường.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"regexp"
	"strings"
)

// Config là cấu hình của server. DatabaseURL chứa mật khẩu, không ghi vào log.
type Config struct {
	DatabaseURL       string
	ListenAddr        string
	TrustedProxies    []netip.Prefix
	MinDesktopVersion string
	LogLevel          slog.Level
}

var versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// Load đọc cấu hình bằng getenv, thường là os.Getenv. Biến rỗng được coi như không đặt.
func Load(getenv func(string) string) (Config, error) {
	get := func(name, fallback string) string {
		if value := strings.TrimSpace(getenv(name)); value != "" {
			return value
		}
		return fallback
	}

	cfg := Config{
		DatabaseURL:       get("DATABASE_URL", ""),
		ListenAddr:        get("LISTEN_ADDR", ":8080"),
		MinDesktopVersion: get("MIN_DESKTOP_VERSION", "0.1.0"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("thiếu biến môi trường DATABASE_URL")
	}
	if _, _, err := net.SplitHostPort(cfg.ListenAddr); err != nil {
		return Config{}, fmt.Errorf("LISTEN_ADDR phải có dạng host:port: %w", err)
	}
	if !versionPattern.MatchString(cfg.MinDesktopVersion) {
		return Config{}, fmt.Errorf("MIN_DESKTOP_VERSION phải có dạng 1.2.3, không phải %q", cfg.MinDesktopVersion)
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("LOG_LEVEL phải là debug, info, warn hoặc error: %w", err)
	}
	if proxies := get("TRUSTED_PROXIES", ""); proxies != "" {
		for cidr := range strings.SplitSeq(proxies, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(cidr))
			if err != nil {
				return Config{}, fmt.Errorf("TRUSTED_PROXIES phải là danh sách CIDR, cách nhau bằng dấu phẩy: %w", err)
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, prefix.Masked())
		}
	}
	return cfg, nil
}
