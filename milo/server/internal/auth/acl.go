package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"milo/server/internal/config"
)

// GenerateACLFile writes Mononoke's --acl-file JSON mapping every configured
// repository to all registered Milo users' X509_SUBJECT_NAME identities.
func GenerateACLFile(cfg *config.MiloConfig, users []User) error {
	allIdents := make([]string, 0, len(users)+1)
	adminIdents := make([]string, 0, len(users)+1)

	// Always include the local server identity for internal tooling.
	allIdents = append(allIdents, "X509_SUBJECT_NAME:CN=localhost,O=Milo")
	adminIdents = append(adminIdents, "X509_SUBJECT_NAME:CN=localhost,O=Milo")

	for _, u := range users {
		ident := "X509_SUBJECT_NAME:CN=" + u.Username
		allIdents = append(allIdents, ident)
		if u.Role == RoleAdmin {
			adminIdents = append(adminIdents, ident)
		}
	}

	repos := make(map[string]any, len(cfg.Repos))
	for _, r := range cfg.Repos {
		writeIdents := allIdents
		if r.ReadOnly {
			writeIdents = adminIdents
		}
		repos[r.Name] = map[string]any{
			"actions": map[string]any{
				"read":            allIdents,
				"write":           writeIdents,
				"bypass_readonly": adminIdents,
			},
		}
	}

	doc := map[string]any{
		"repos": repos,
	}

	aclPath := cfg.ACLFilePath()
	if err := os.MkdirAll(filepath.Dir(aclPath), 0o755); err != nil {
		return fmt.Errorf("mkdir acl dir: %w", err)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal acl file: %w", err)
	}
	tmp := aclPath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write temp acl file: %w", err)
	}
	if err := os.Rename(tmp, aclPath); err != nil {
		return fmt.Errorf("replace acl file: %w", err)
	}
	return nil
}
