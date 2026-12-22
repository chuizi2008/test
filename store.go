package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func appDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return dataDir(filepath.Dir(exe))
}

func configPath() (string, error) {
	dir, err := appDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func legacyConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Octopus", "config.json"), nil
}

func defaultSaveDir() string {
	dir, err := appDir()
	if err != nil {
		return "files"
	}
	return filepath.Join(dir, "files")
}

func loadConfig() Config {
	cfg := Config{
		Server:  "127.0.0.1:7457",
		SaveDir: defaultSaveDir(),
	}
	path, err := configPath()
	if err != nil {
		return cfg
	}
	buf, err := os.ReadFile(path)
	migrated := false
	if err != nil {
		if old, oerr := legacyConfigPath(); oerr == nil {
			if legacy, rerr := os.ReadFile(old); rerr == nil {
				buf = legacy
				migrated = true
			}
		}
	}
	if len(buf) == 0 {
		return cfg
	}
	_ = json.Unmarshal(buf, &cfg)
	cfg.Server = normalizeHost(cfg.Server)
	if cfg.Server == "" {
		cfg.Server = "127.0.0.1:7457"
	}
	if strings.TrimSpace(cfg.SaveDir) == "" {
		cfg.SaveDir = defaultSaveDir()
	}
	if migrated {
		_ = saveConfig(cfg)
	}
	return cfg
}

func saveConfig(cfg Config) error {
	cfg.Server = normalizeHost(cfg.Server)
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.SaveDir, 0o755); err != nil {
		return err
	}
	buf, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func normalizeHost(s string) string {
	s = strings.TrimSpace(s)
	for _, prefix := range []string{"http://", "https://", "ws://", "wss://"} {
		s = strings.TrimPrefix(s, prefix)
	}
	return strings.TrimRight(s, "/")
}
