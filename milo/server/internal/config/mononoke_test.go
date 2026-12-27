package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrInitAndGenerateMononokeConfig(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")

	cfg, err := LoadOrInit(tmp, dataDir)
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	if len(cfg.Repos) != 1 || cfg.Repos[0].Name != "default" {
		t.Fatalf("unexpected default repos: %+v", cfg.Repos)
	}
	if !cfg.Services.Git.Enabled || cfg.Services.Git.Port != 8444 {
		t.Fatalf("unexpected default git service config: %+v", cfg.Services.Git)
	}
	if !cfg.Services.LFS.Enabled || cfg.Services.LFS.Port != 8445 {
		t.Fatalf("unexpected default lfs service config: %+v", cfg.Services.LFS)
	}

	if err := GenerateMononokeConfig(cfg); err != nil {
		t.Fatalf("GenerateMononokeConfig: %v", err)
	}

	depPath := filepath.Join(cfg.MononokeConfigDir(), "deployments", cfg.DeploymentName+".json")
	raw, err := os.ReadFile(depPath)
	if err != nil {
		t.Fatalf("read deployment json: %v", err)
	}
	if !json.Valid(raw) {
		t.Fatalf("deployment json is invalid")
	}

	repoPath := filepath.Join(cfg.MononokeConfigDir(), "repos", "default.json")
	rawRepo, err := os.ReadFile(repoPath)
	if err != nil {
		t.Fatalf("read repo spec json: %v", err)
	}
	if !json.Valid(rawRepo) {
		t.Fatalf("repo spec json is invalid")
	}
}
