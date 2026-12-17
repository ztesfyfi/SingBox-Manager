package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	ListenAddr string
	DatabasePath string
}

func Load() Config {
	dataDir := value("SINGBOX_MANAGER_DATA", "./data")
	if err := os.MkdirAll(dataDir, 0700); err != nil { panic(err) }
	return Config{
		ListenAddr: value("SINGBOX_MANAGER_LISTEN", "127.0.0.1:8080"),
		DatabasePath: value("SINGBOX_MANAGER_DB", filepath.Join(dataDir, "manager.db")),
	}
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" { return v }
	return fallback
}
