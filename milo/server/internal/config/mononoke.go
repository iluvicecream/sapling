package config

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed just_knobs.json
var defaultJustKnobsJSON []byte

// MononokeService Thrift enum integer values from
// configerator/structs/scm/mononoke/repos/repos.thrift.
const (
	ServiceCommand    = "1"
	ServiceSLAPIServer = "2"
	ServiceSCSServer   = "3"
	ServiceGitServer   = "4"
	ServiceLFSServer   = "5"
)

// RawCommitIdentityScheme Thrift enum values.
const (
	SchemeBonsai = 1
	SchemeHg     = 2
	SchemeGit    = 3
)

func schemeToInt(s string) int {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "BONSAI":
		return SchemeBonsai
	case "GIT":
		return SchemeGit
	default:
		return SchemeHg
	}
}

// GenerateMononokeConfig writes a self-contained Mononoke --config directory:
//
//	<MononokeConfigDir>/
//	  deployments/<DeploymentName>.json
//	  repos/<repo_name>.json
//
// backed by local SQLite metadata and local fileblob storage under StorageDir().
func GenerateMononokeConfig(cfg *MiloConfig) error {
	cfgDir := cfg.MononokeConfigDir()
	deploymentsDir := filepath.Join(cfgDir, "deployments")
	reposDir := filepath.Join(cfgDir, "repos")
	storageDir := cfg.StorageDir()
	sqlDir := filepath.Join(storageDir, "monsql")
	blobDir := filepath.Join(storageDir, "blobs")

	for _, d := range []string{deploymentsDir, reposDir, sqlDir, blobDir, cfg.LocalConfigeratorDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", d, err)
		}
	}

	deploymentRepos := make([]map[string]any, 0, len(cfg.Repos))
	for _, r := range cfg.Repos {
		specPath := r.Name
		deploymentRepos = append(deploymentRepos, map[string]any{
			"repo_name":       r.Name,
			"repo_id":         r.ID,
			"spec_path":       specPath,
			"is_deep_sharded": false,
			"enabled":         r.Enabled,
			"services": map[string]bool{
				ServiceCommand:     true,
				ServiceSLAPIServer: true,
				ServiceSCSServer:   true,
				ServiceGitServer:   true,
				ServiceLFSServer:   true,
			},
		})

		repoSpec := map[string]any{
			"repo_id":                        r.ID,
			"repo_name":                      r.Name,
			"hipster_acl":                    r.Name,
			"enabled":                        r.Enabled,
			"readonly":                       r.ReadOnly,
			"default_commit_identity_scheme": schemeToInt(r.DefaultCommitIdentityScheme),
			"tiers":                          []string{"milo"},
			"t_shirt_size":                   0,
			"sharding_regions":               0,
			"repo_config": map[string]any{
				"storage_config": "local_storage",
				"redaction":      false,
				"pushrebase": map[string]any{
					"rewritedates": true,
				},
				"push": map[string]any{
					"pure_push_allowed": true,
				},
				"derived_data_config": map[string]any{
					"enabled_config_name": "default",
					"available_configs": map[string]any{
						"default": map[string]any{
							"types": []string{
								"acl_manifests",
								"blame",
								"bssm_v3",
								"ccsm",
								"changeset_info",
								"content_manifests",
								"deleted_manifest",
								"fastlog",
								"filenodes",
								"fsnodes",
								"git_commits",
								"git_delta_manifests_v2",
								"hg_augmented_manifests",
								"hgchangesets",
								"skeleton_manifests",
								"skeleton_manifests_v2",
								"unodes",
							},
						},
					},
				},
				"infinitepush": map[string]any{
					"allow_writes": true,
				},
				"source_control_service": map[string]any{
					"permit_writes":                !r.ReadOnly,
					"permit_service_writes":        !r.ReadOnly,
					"permit_commits_without_parents": true,
				},
			},
		}

		repoFile := filepath.Join(reposDir, specPath+".json")
		if err := writeJSONAtomic(repoFile, repoSpec); err != nil {
			return fmt.Errorf("write repo spec %s: %w", r.Name, err)
		}
	}

	deployment := map[string]any{
		"common": map[string]any{
			"security_config": []any{},
		},
		"storage": map[string]any{
			"local_storage": map[string]any{
				"metadata": map[string]any{
					"local": map[string]any{
						"local_db_path": sqlDir,
					},
				},
				"blobstore": map[string]any{
					"blob_files": map[string]any{
						"path": blobDir,
					},
				},
				"mutable_blobstore": map[string]any{
					"blob_files": map[string]any{
						"path": blobDir,
					},
				},
			},
		},
		"services": map[string]any{
			ServiceCommand: map[string]any{
				"legacy_tier": "milo",
			},
			ServiceSLAPIServer: map[string]any{
				"legacy_tier": "milo",
			},
			ServiceSCSServer: map[string]any{
				"legacy_tier": "milo",
			},
			ServiceGitServer: map[string]any{
				"legacy_tier": "milo",
			},
			ServiceLFSServer: map[string]any{
				"legacy_tier": "milo",
			},
		},
		"repos": deploymentRepos,
	}

	depFile := filepath.Join(deploymentsDir, cfg.DeploymentName+".json")
	if err := writeJSONAtomic(depFile, deployment); err != nil {
		return fmt.Errorf("write deployment %s: %w", cfg.DeploymentName, err)
	}

	// Seed minimal local-configerator JSON files required by Mononoke's repo_factory.
	localCfgr := cfg.LocalConfigeratorDir()
	cfgrDefaults := map[string]any{
		"scm/mononoke/repos/commitsyncmaps/all":     map[string]any{"repos": map[string]any{}},
		"scm/mononoke/repos/commitsyncmaps/current": map[string]any{"repos": map[string]any{}},
		"scm/mononoke/pushredirect/enable":          map[string]any{"per_repo": map[string]any{}},
		"scm/mononoke/ratelimiting/ratelimits": map[string]any{
			"rate_limits":                   []any{},
			"load_shed_limits":              []any{},
			"datacenter_prefix_capacity":    map[string]any{},
			"commits_per_author":            map[string]any{"status": 0, "limit": 0, "window": 60},
			"total_file_changes":            map[string]any{"status": 0, "limit": 0, "window": 60},
			"edenapi_qps":                   map[string]any{"status": 0, "limit": 0, "window": 60},
		},
		"scm/mononoke/observability/observability_config": map[string]any{
			"slog_config":  map[string]any{"level": 4},
			"scuba_config": map[string]any{"level": 0, "verbose_sessions": []any{}, "verbose_unixnames": []any{}, "verbose_source_hostnames": []any{}},
		},
	}
	for rel, content := range cfgrDefaults {
		p := filepath.Join(localCfgr, rel)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			if err := writeJSONAtomic(p, content); err != nil {
				return fmt.Errorf("write local-configerator %s: %w", rel, err)
			}
		}
	}

	// Seed default JustKnobs config so Mononoke's OSS JustKnobs facade never panics/stalls.
	jkPath := filepath.Join(localCfgr, "just_knobs.json")
	if _, err := os.Stat(jkPath); os.IsNotExist(err) {
		if err := os.WriteFile(jkPath, defaultJustKnobsJSON, 0o644); err != nil {
			return fmt.Errorf("write just_knobs.json: %w", err)
		}
	}
	return nil
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
