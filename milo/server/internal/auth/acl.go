package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"milo/server/internal/config"
)

// GenerateACLFile writes Mononoke's --acl-file JSON enforcing per-repository
// visibility and reader/writer ACLs mapped to X509_SUBJECT_NAME identities.
func GenerateACLFile(cfg *config.MiloConfig, users []User) error {
	// Include both OpenSSL/RFC2253 subject orderings for the local server cert.
	localServerIdents := []string{
		"X509_SUBJECT_NAME:O=Milo,CN=localhost",
		"X509_SUBJECT_NAME:CN=localhost,O=Milo",
	}

	sortedUsers := make([]User, len(users))
	copy(sortedUsers, users)
	sort.Slice(sortedUsers, func(i, j int) bool {
		return sortedUsers[i].Username < sortedUsers[j].Username
	})

	adminIdents := append([]string(nil), localServerIdents...)
	for _, u := range sortedUsers {
		if u.Role == RoleAdmin {
			adminIdents = append(adminIdents, "X509_SUBJECT_NAME:CN="+u.Username)
		}
	}

	repos := make(map[string]any, len(cfg.Repos))
	for _, r := range cfg.Repos {
		readIdents := append([]string(nil), localServerIdents...)
		writeIdents := append([]string(nil), localServerIdents...)

		for _, u := range sortedUsers {
			ident := "X509_SUBJECT_NAME:CN=" + u.Username
			isAdmin := u.Role == RoleAdmin
			if r.CanUserRead(u.Username, isAdmin) {
				readIdents = append(readIdents, ident)
			}
			if r.CanUserWrite(u.Username, isAdmin) {
				writeIdents = append(writeIdents, ident)
			}
		}

		repos[r.Name] = map[string]any{
			"actions": map[string]any{
				"read":            readIdents,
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
