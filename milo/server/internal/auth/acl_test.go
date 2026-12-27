package auth

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"milo/server/internal/config"
)

func TestGenerateACLFilePerRepoPermissions(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.DefaultConfig(tmp, tmp)
	cfg.Repos = []config.RepoEntry{
		{
			ID:         0,
			Name:       "secret",
			Enabled:    true,
			Visibility: config.VisibilityPrivate,
			ACL: config.RepoACL{
				Readers: []string{"alice"},
				Writers: []string{"bob"},
			},
		},
		{
			ID:         1,
			Name:       "open",
			Enabled:    true,
			Visibility: config.VisibilityPublic,
			ACL: config.RepoACL{
				Writers: []string{"bob"},
			},
		},
		{
			ID:         2,
			Name:       "locked",
			Enabled:    true,
			ReadOnly:   true,
			Visibility: config.VisibilityPrivate,
			ACL: config.RepoACL{
				Writers: []string{"bob"},
			},
		},
	}

	users := []User{
		{Username: "admin", Role: RoleAdmin},
		{Username: "alice", Role: RoleUser},
		{Username: "bob", Role: RoleUser},
		{Username: "carol", Role: RoleUser},
	}

	if err := GenerateACLFile(cfg, users); err != nil {
		t.Fatalf("GenerateACLFile: %v", err)
	}

	raw, err := os.ReadFile(cfg.ACLFilePath())
	if err != nil {
		t.Fatalf("read acl file: %v", err)
	}

	var parsed struct {
		Repos map[string]struct {
			Actions map[string][]string `json:"actions"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal acl: %v", err)
	}

	// Private repo "secret": admin, alice, bob can read; carol cannot. Only admin & bob can write.
	secRead := parsed.Repos["secret"].Actions["read"]
	if !slices.Contains(secRead, "X509_SUBJECT_NAME:CN=alice") || !slices.Contains(secRead, "X509_SUBJECT_NAME:CN=bob") {
		t.Fatalf("expected alice and bob in secret read: %v", secRead)
	}
	if slices.Contains(secRead, "X509_SUBJECT_NAME:CN=carol") {
		t.Fatalf("carol must not be in secret read: %v", secRead)
	}
	secWrite := parsed.Repos["secret"].Actions["write"]
	if slices.Contains(secWrite, "X509_SUBJECT_NAME:CN=alice") || !slices.Contains(secWrite, "X509_SUBJECT_NAME:CN=bob") {
		t.Fatalf("unexpected secret write list: %v", secWrite)
	}

	// Public repo "open": everyone (including carol) can read; only admin & bob can write.
	openRead := parsed.Repos["open"].Actions["read"]
	if !slices.Contains(openRead, "X509_SUBJECT_NAME:CN=carol") {
		t.Fatalf("expected carol in public repo read: %v", openRead)
	}
	openWrite := parsed.Repos["open"].Actions["write"]
	if slices.Contains(openWrite, "X509_SUBJECT_NAME:CN=carol") || !slices.Contains(openWrite, "X509_SUBJECT_NAME:CN=bob") {
		t.Fatalf("unexpected open write list: %v", openWrite)
	}

	// Readonly private repo "locked": bob cannot write even though listed in Writers.
	lockedWrite := parsed.Repos["locked"].Actions["write"]
	if slices.Contains(lockedWrite, "X509_SUBJECT_NAME:CN=bob") {
		t.Fatalf("readonly repo must not allow non-admin writes: %v", lockedWrite)
	}
}
