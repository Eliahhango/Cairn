package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"listen_addr":"127.0.0.1:9999","database_dsn":"postgres://file/db"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAIRN_CONFIG", cfgPath)
	t.Setenv("CAIRN_BASE_DIR", dir)
	t.Setenv("CAIRN_LISTEN_ADDR", "127.0.0.1:8800")
	t.Setenv("CAIRN_PG_DSN", "postgres://env/db")
	t.Setenv("CAIRN_WORKSPACE_ROOT", filepath.Join(dir, "ws"))
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != "127.0.0.1:8800" || cfg.DatabaseDSN != "postgres://env/db" {
		t.Fatalf("env override failed: %+v", cfg)
	}
	if cfg.WorkspaceRoot != filepath.Join(dir, "ws") {
		t.Fatalf("workspace root: %s", cfg.WorkspaceRoot)
	}
	if cfg.MaxSteps != 20 || cfg.MaxBodyBytes != 1<<20 {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
	if _, err := os.Stat(cfg.WorkspaceRoot); err != nil {
		t.Fatalf("workspace root not created: %v", err)
	}
}

func TestDSNRequired(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CAIRN_CONFIG", filepath.Join(dir, "missing.json"))
	t.Setenv("CAIRN_BASE_DIR", dir)
	t.Setenv("CAIRN_PG_DSN", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.DSN(); err == nil {
		t.Fatal("expected missing DSN error")
	}
}
