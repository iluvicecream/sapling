package api

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SyncBookmarks mirrors Sapling top-level branch bookmarks (<name>) and Git
// branch bookmarks (heads/<name>) in Mononoke's local SQLite metadata DB, and
// ensures git_symbolic_refs has a default HEAD symref for bare `git clone`.
//
// direction: "hg_to_git" | "git_to_hg" | "both"
func (s *Server) SyncBookmarks(repoName, direction string) error {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil
	}
	dbPath := filepath.Join(cfg.StorageDir(), "monsql", "sqlite_dbs")
	if _, err := os.Stat(dbPath); err != nil {
		return nil
	}

	var repoIDs []int32
	if repoName != "" {
		if r, ok := s.findRepo(repoName); ok {
			repoIDs = append(repoIDs, r.ID)
		}
	} else {
		for _, r := range cfg.Repos {
			repoIDs = append(repoIDs, r.ID)
		}
	}
	if len(repoIDs) == 0 {
		return nil
	}

	var sql strings.Builder
	sql.WriteString("PRAGMA busy_timeout = 30000;\n")

	for _, id := range repoIDs {
		switch direction {
		case "hg_to_git":
			fmt.Fprintf(&sql, `
INSERT OR REPLACE INTO bookmarks (repo_id, name, changeset_id, hg_kind, category, log_id)
SELECT repo_id, CAST('heads/' || CAST(name AS TEXT) AS BLOB), changeset_id, hg_kind, category, log_id
FROM bookmarks
WHERE repo_id = %d
  AND CAST(category AS TEXT) = 'branch'
  AND instr(CAST(name AS TEXT), '/') = 0;
`, id)
		case "git_to_hg":
			fmt.Fprintf(&sql, `
INSERT OR REPLACE INTO bookmarks (repo_id, name, changeset_id, hg_kind, category, log_id)
SELECT repo_id, CAST(substr(CAST(name AS TEXT), 7) AS BLOB), changeset_id, hg_kind, category, log_id
FROM bookmarks
WHERE repo_id = %d
  AND CAST(category AS TEXT) = 'branch'
  AND CAST(name AS TEXT) LIKE 'heads/%%'
  AND instr(substr(CAST(name AS TEXT), 7), '/') = 0;
`, id)
		default: // "both": backfill missing mirrors without clobbering newer updates
			fmt.Fprintf(&sql, `
INSERT OR IGNORE INTO bookmarks (repo_id, name, changeset_id, hg_kind, category, log_id)
SELECT repo_id, CAST('heads/' || CAST(name AS TEXT) AS BLOB), changeset_id, hg_kind, category, log_id
FROM bookmarks
WHERE repo_id = %d
  AND CAST(category AS TEXT) = 'branch'
  AND instr(CAST(name AS TEXT), '/') = 0;

INSERT OR IGNORE INTO bookmarks (repo_id, name, changeset_id, hg_kind, category, log_id)
SELECT repo_id, CAST(substr(CAST(name AS TEXT), 7) AS BLOB), changeset_id, hg_kind, category, log_id
FROM bookmarks
WHERE repo_id = %d
  AND CAST(category AS TEXT) = 'branch'
  AND CAST(name AS TEXT) LIKE 'heads/%%'
  AND instr(substr(CAST(name AS TEXT), 7), '/') = 0;
`, id, id)
		}

		// Ensure Git HEAD symbolic ref points to main, master, or first heads/* branch.
		fmt.Fprintf(&sql, `
INSERT OR IGNORE INTO git_symbolic_refs (repo_id, symref_name, ref_name, ref_type)
SELECT %d, CAST('HEAD' AS BLOB),
  CAST(substr(CAST(name AS TEXT), 7) AS BLOB),
  CAST('branch' AS BLOB)
FROM bookmarks
WHERE repo_id = %d
  AND CAST(category AS TEXT) = 'branch'
  AND CAST(name AS TEXT) LIKE 'heads/%%'
ORDER BY CASE CAST(name AS TEXT)
  WHEN 'heads/main' THEN 0
  WHEN 'heads/master' THEN 1
  ELSE 2
END, CAST(name AS TEXT)
LIMIT 1;
`, id, id)
	}

	cmd := exec.Command(sqliteBin, dbPath)
	cmd.Stdin = strings.NewReader(sql.String())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		// Ignore if tables haven't been initialized by Mononoke yet.
		if strings.Contains(stderr.String(), "no such table") {
			return nil
		}
		return fmt.Errorf("sync bookmarks: %v (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// StartBookmarkSyncLoop runs a lightweight periodic backfill so Sapling and Git
// bookmarks stay mirrored even for direct pushes.
func (s *Server) StartBookmarkSyncLoop() {
	go func() {
		time.Sleep(3 * time.Second)
		_ = s.SyncBookmarks("", "both")
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			_ = s.SyncBookmarks("", "both")
		}
	}()
}
