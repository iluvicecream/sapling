package scs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Client shells out to the compiled `scsc` CLI against the supervised
// `scs_server` instance, returning structured JSON or raw file bytes.
type Client struct {
	Binary  string
	Host    string
	Timeout time.Duration
}

func NewClient(binary, host string) *Client {
	return &Client{
		Binary:  binary,
		Host:    host,
		Timeout: 30 * time.Second,
	}
}

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	fullArgs := append([]string{"-H", c.Host}, args...)
	cmd := exec.CommandContext(ctx, c.Binary, fullArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("scsc %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.Bytes(), nil
}

func (c *Client) runJSON(ctx context.Context, args ...string) (json.RawMessage, error) {
	raw, err := c.run(ctx, append([]string{"--json"}, args...)...)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage("null"), nil
	}
	// Some scsc commands emit NDJSON (one JSON object per line).
	if json.Valid(trimmed) {
		return json.RawMessage(trimmed), nil
	}
	lines := bytes.Split(trimmed, []byte("\n"))
	items := make([]json.RawMessage, 0, len(lines))
	for _, line := range lines {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if !json.Valid(line) {
			return nil, fmt.Errorf("invalid json from scsc: %s", string(line))
		}
		items = append(items, json.RawMessage(line))
	}
	out, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(out), nil
}

func (c *Client) Repos(ctx context.Context) (json.RawMessage, error) {
	return c.runJSON(ctx, "repos")
}

func (c *Client) RepoInfo(ctx context.Context, repo string) (json.RawMessage, error) {
	return c.runJSON(ctx, "repo-info", "-R", repo)
}

func (c *Client) runJSONList(ctx context.Context, args ...string) (json.RawMessage, error) {
	raw, err := c.runJSON(ctx, args...)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage("[]"), nil
	}
	if trimmed[0] == '[' {
		return json.RawMessage(trimmed), nil
	}
	out := make([]byte, 0, len(trimmed)+2)
	out = append(out, '[')
	out = append(out, trimmed...)
	out = append(out, ']')
	return json.RawMessage(out), nil
}

func (c *Client) ListBookmarks(ctx context.Context, repo string, limit int) (json.RawMessage, error) {
	args := []string{"list-bookmarks", "-R", repo}
	if limit > 0 {
		args = append(args, "--limit", strconv.Itoa(limit))
	}
	return c.runJSONList(ctx, args...)
}

func revArgs(bookmark, commitID string) []string {
	if commitID != "" {
		return []string{"-i", commitID}
	}
	if bookmark != "" {
		return []string{"-B", bookmark}
	}
	return []string{"-B", "main"}
}

func (c *Client) ListDir(ctx context.Context, repo, bookmark, commitID, path string) (json.RawMessage, error) {
	args := []string{"ls", "-R", repo, "-a", "-l"}
	args = append(args, revArgs(bookmark, commitID)...)
	if path != "" {
		args = append(args, "-p", path)
	}
	return c.runJSONList(ctx, args...)
}

func (c *Client) FindFiles(ctx context.Context, repo, bookmark, commitID string) (json.RawMessage, error) {
	args := []string{"find-files", "-R", repo}
	args = append(args, revArgs(bookmark, commitID)...)
	return c.runJSONList(ctx, args...)
}

func (c *Client) CatFile(ctx context.Context, repo, bookmark, commitID, path string) ([]byte, error) {
	args := []string{"cat", "-R", repo}
	args = append(args, revArgs(bookmark, commitID)...)
	args = append(args, "-p", path)
	return c.run(ctx, args...)
}

func (c *Client) CommitInfo(ctx context.Context, repo, bookmark, commitID, path string) (json.RawMessage, error) {
	args := []string{"info", "-R", repo}
	args = append(args, revArgs(bookmark, commitID)...)
	if path != "" {
		args = append(args, "-p", path)
	}
	return c.runJSON(ctx, args...)
}

func (c *Client) Log(ctx context.Context, repo, bookmark, commitID, path string, limit int) (json.RawMessage, error) {
	args := []string{"log", "-R", repo}
	args = append(args, revArgs(bookmark, commitID)...)
	if path != "" {
		args = append(args, "-p", path)
	}
	if limit > 0 {
		args = append(args, "-l", strconv.Itoa(limit))
	}
	return c.runJSON(ctx, args...)
}

func (c *Client) Diff(ctx context.Context, repo, commitID string) ([]byte, error) {
	args := []string{"diff", "-R", repo, "-i", commitID}
	return c.run(ctx, args...)
}
