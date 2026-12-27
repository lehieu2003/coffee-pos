package config

import (
	"log/slog"
	"net/netip"
	"reflect"
	"strings"
	"testing"
)

const testURL = "postgres://app@localhost/coffee"

func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	for _, value := range []string{"", "  "} {
		_, err := Load(env(map[string]string{"DATABASE_URL": value}))
		if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
			t.Errorf("DATABASE_URL=%q: err = %v, cần lỗi nêu tên biến", value, err)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	got, err := Load(env(map[string]string{"DATABASE_URL": testURL}))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		DatabaseURL:       testURL,
		ListenAddr:        ":8080",
		MinDesktopVersion: "0.1.0",
		LogLevel:          slog.LevelInfo,
		TransferMode:      TransferOff,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, cần %+v", got, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	got, err := Load(env(map[string]string{
		"DATABASE_URL":        testURL,
		"LISTEN_ADDR":         "127.0.0.1:9000",
		"TRUSTED_PROXIES":     "192.0.2.7/24, 2001:db8::/32",
		"MIN_DESKTOP_VERSION": "1.2.3",
		"LOG_LEVEL":           "debug",
		"TRANSFER_MODE":       " demo ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		DatabaseURL:       testURL,
		ListenAddr:        "127.0.0.1:9000",
		TrustedProxies:    []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("2001:db8::/32")},
		MinDesktopVersion: "1.2.3",
		LogLevel:          slog.LevelDebug,
		TransferMode:      TransferDemo,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, cần %+v", got, want)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := map[string][]string{
		"LISTEN_ADDR":         {"8080", "localhost"},
		"TRUSTED_PROXIES":     {"192.0.2.1", "192.0.2.0/24,", "proxy"},
		"MIN_DESKTOP_VERSION": {"1.2", "v1.2.3", "mới"},
		"LOG_LEVEL":           {"verbose"},
		"TRANSFER_MODE":       {"on", "DEMO", "true"},
	}
	for name, values := range tests {
		for _, value := range values {
			_, err := Load(env(map[string]string{"DATABASE_URL": testURL, name: value}))
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("%s=%q: err = %v, cần lỗi nêu tên biến", name, value, err)
			}
		}
	}
}
