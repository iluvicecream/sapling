package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// MiloConfig holds the top-level configuration for the Milo control plane and
// the services it supervises (Mononoke SLAPI, SCS, optional Git/LFS servers,
// and the Admin & Forge web UIs).
type MiloConfig struct {
	ListenAddr     string         `json:"listen_addr"`
	DataDir        string         `json:"data_dir"`
	DeploymentName string         `json:"deployment_name"`
	Binaries       BinariesConfig `json:"binaries"`
	Services       ServicesConfig `json:"services"`
	Repos          []RepoEntry    `json:"repos"`
}

type BinariesConfig struct {
	Mononoke  string `json:"mononoke"`
	SCSServer string `json:"scs_server"`
	SCSC      string `json:"scsc"`
	GitServer string `json:"git_server,omitempty"`
	LFSServer string `json:"lfs_server,omitempty"`
}

type ServicesConfig struct {
	SLAPI SLAPIConfig `json:"slapi"`
	SCS   SCSConfig   `json:"scs"`
	Admin WebUIConfig `json:"admin"`
	Forge WebUIConfig `json:"forge"`
}

type SLAPIConfig struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	ReadOnly bool   `json:"readonly"`
	TLSCert  string `json:"tls_cert,omitempty"`
	TLSKey   string `json:"tls_key,omitempty"`
	TLSCA    string `json:"tls_ca,omitempty"`
}

type SCSConfig struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
}

type WebUIConfig struct {
	Enabled bool   `json:"enabled"`
	Dir     string `json:"dir"`
	Port    int    `json:"port"`
	Command string `json:"command,omitempty"`
}

type RepoEntry struct {
	ID          int32  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Enabled     bool   `json:"enabled"`
	ReadOnly    bool   `json:"readonly"`
	// DefaultCommitIdentityScheme: "BONSAI" | "HG" | "GIT"
	DefaultCommitIdentityScheme string `json:"default_commit_identity_scheme,omitempty"`
}

// DefaultConfig creates a sensible default MiloConfig rooted at dataDir,
// auto-discovering compiled Mononoke binaries in _dist if present.
func DefaultConfig(rootDir, dataDir string) *MiloConfig {
	binDir := detectBinaryDir(rootDir)
	bin := func(name string) string {
		if binDir != "" {
			p := filepath.Join(binDir, name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		return name
	}

	return &MiloConfig{
		ListenAddr:     "127.0.0.1:8080",
		DataDir:        dataDir,
		DeploymentName: "milo",
		Binaries: BinariesConfig{
			Mononoke:  bin("mononoke"),
			SCSServer: bin("scs_server"),
			SCSC:      bin("scsc"),
			GitServer: bin("git_server"),
			LFSServer: bin("lfs_server"),
		},
		Services: ServicesConfig{
			SLAPI: SLAPIConfig{
				Enabled:  true,
				Host:     "127.0.0.1",
				Port:     8443,
				ReadOnly: false,
			},
			SCS: SCSConfig{
				Enabled: true,
				Host:    "127.0.0.1",
				Port:    8367,
			},
			Admin: WebUIConfig{
				Enabled: true,
				Dir:     filepath.Join(rootDir, "milo", "admin"),
				Port:    5173,
				Command: "npm run dev -- --port 5173 --host 127.0.0.1",
			},
			Forge: WebUIConfig{
				Enabled: true,
				Dir:     filepath.Join(rootDir, "milo", "forge"),
				Port:    5174,
				Command: "npm run dev -- --port 5174 --host 127.0.0.1",
			},
		},
		Repos: []RepoEntry{
			{
				ID:                          0,
				Name:                        "default",
				Description:                 "Default Mononoke repository",
				Enabled:                     true,
				ReadOnly:                    false,
				DefaultCommitIdentityScheme: "HG",
			},
		},
	}
}

func detectBinaryDir(rootDir string) string {
	var platformDir string
	switch runtime.GOOS {
	case "darwin":
		platformDir = "mononoke-macos-" + runtime.GOARCH
	case "linux":
		arch := runtime.GOARCH
		if arch == "amd64" {
			arch = "x86_64"
		}
		platformDir = "mononoke-linux-" + arch
	}
	candidates := []string{
		filepath.Join(rootDir, "_dist", platformDir),
		filepath.Join(rootDir, "eden", "mononoke", "target", "release"),
	}
	for _, dir := range candidates {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	return ""
}

func (c *MiloConfig) ConfigFilePath() string {
	return filepath.Join(c.DataDir, "milo.json")
}

func (c *MiloConfig) MononokeConfigDir() string {
	return filepath.Join(c.DataDir, "mononoke-config")
}

func (c *MiloConfig) LocalConfigeratorDir() string {
	return filepath.Join(c.DataDir, "local-configerator")
}

func (c *MiloConfig) StorageDir() string {
	return filepath.Join(c.DataDir, "storage")
}

func (c *MiloConfig) CertsDir() string {
	return filepath.Join(c.DataDir, "certs")
}

func (c *MiloConfig) LogsDir() string {
	return filepath.Join(c.DataDir, "logs")
}

func (c *MiloConfig) EffectiveTLSCert() string {
	if c.Services.SLAPI.TLSCert != "" {
		return c.Services.SLAPI.TLSCert
	}
	return filepath.Join(c.CertsDir(), "server.crt")
}

func (c *MiloConfig) EffectiveTLSKey() string {
	if c.Services.SLAPI.TLSKey != "" {
		return c.Services.SLAPI.TLSKey
	}
	return filepath.Join(c.CertsDir(), "server.key")
}

func (c *MiloConfig) EffectiveTLSCA() string {
	if c.Services.SLAPI.TLSCA != "" {
		return c.Services.SLAPI.TLSCA
	}
	return filepath.Join(c.CertsDir(), "ca.crt")
}

func (c *MiloConfig) EffectiveTLSCAKey() string {
	return filepath.Join(c.CertsDir(), "ca.key.enc")
}

func (c *MiloConfig) KeysDir() string {
	return filepath.Join(c.DataDir, "keys")
}

func (c *MiloConfig) ACLFilePath() string {
	return filepath.Join(c.DataDir, "acls.json")
}

func LoadOrInit(rootDir, dataDir string) (*MiloConfig, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	cfgPath := filepath.Join(dataDir, "milo.json")
	data, err := os.ReadFile(cfgPath)
	if os.IsNotExist(err) {
		cfg := DefaultConfig(rootDir, dataDir)
		if err := cfg.Save(); err != nil {
			return nil, err
		}
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", cfgPath, err)
	}
	var cfg MiloConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", cfgPath, err)
	}
	if cfg.DataDir == "" {
		cfg.DataDir = dataDir
	}
	if cfg.DeploymentName == "" {
		cfg.DeploymentName = "milo"
	}
	return &cfg, nil
}

func (c *MiloConfig) Save() error {
	if err := os.MkdirAll(c.DataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal milo config: %w", err)
	}
	tmp := c.ConfigFilePath() + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmp, c.ConfigFilePath()); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}
