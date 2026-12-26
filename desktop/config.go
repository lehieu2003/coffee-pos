package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// config là cài đặt của máy này, không chứa bí mật.
type config struct {
	ServerURL string `json:"server_url"`
}

// readConfig đọc cài đặt; file chưa có hoặc hỏng thì coi như chưa cài đặt gì.
func readConfig(path string) config {
	var c config
	data, err := os.ReadFile(path) //nolint:gosec // Đường dẫn do app chọn.
	if err != nil || json.Unmarshal(data, &c) != nil {
		return config{}
	}
	return c
}

// writeConfig thay file một lần, để tắt máy giữa chừng không làm hỏng file cũ.
func writeConfig(path string, c config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "config-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(append(data, '\n'))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
