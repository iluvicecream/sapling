package supervisor

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"milo/server/internal/certs"
	"milo/server/internal/config"
	"milo/server/internal/tinkcrypto"
)

type State string

const (
	StateStopped  State = "stopped"
	StateStarting State = "starting"
	StateRunning  State = "running"
	StateFailed   State = "failed"
)

type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream"` // "stdout" | "stderr" | "system"
	Line      string    `json:"line"`
}

type ServiceStatus struct {
	Name         string     `json:"name"`
	Enabled      bool       `json:"enabled"`
	State        State      `json:"state"`
	PID          int        `json:"pid,omitempty"`
	Address      string     `json:"address,omitempty"`
	Command      string     `json:"command,omitempty"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	StoppedAt    *time.Time `json:"stopped_at,omitempty"`
	LastExitCode *int       `json:"last_exit_code,omitempty"`
	LastError    string     `json:"last_error,omitempty"`
}

type managedService struct {
	mu           sync.Mutex
	name         string
	state        State
	cmd          *exec.Cmd
	pid          int
	address      string
	cmdDisplay   string
	startedAt    *time.Time
	stoppedAt    *time.Time
	lastExitCode *int
	lastError    string
	doneCh       chan struct{}

	logs    []LogEntry
	maxLogs int
	subs    map[chan LogEntry]struct{}
	logFile *os.File
}

func newManagedService(name string) *managedService {
	return &managedService{
		name:    name,
		state:   StateStopped,
		maxLogs: 1000,
		subs:    make(map[chan LogEntry]struct{}),
	}
}

func (m *managedService) appendLog(stream, line string) {
	entry := LogEntry{
		Timestamp: time.Now().UTC(),
		Stream:    stream,
		Line:      line,
	}
	m.mu.Lock()
	if len(m.logs) >= m.maxLogs {
		m.logs = append(m.logs[1:], entry)
	} else {
		m.logs = append(m.logs, entry)
	}
	if m.logFile != nil {
		fmt.Fprintf(m.logFile, "%s [%s] %s\n", entry.Timestamp.Format(time.RFC3339), stream, line)
	}
	for ch := range m.subs {
		select {
		case ch <- entry:
		default:
			// Drop if subscriber is slow.
		}
	}
	m.mu.Unlock()
}

func (m *managedService) recentLogs(limit int) []LogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 || limit >= len(m.logs) {
		out := make([]LogEntry, len(m.logs))
		copy(out, m.logs)
		return out
	}
	out := make([]LogEntry, limit)
	copy(out, m.logs[len(m.logs)-limit:])
	return out
}

func (m *managedService) subscribe() (chan LogEntry, func()) {
	ch := make(chan LogEntry, 128)
	m.mu.Lock()
	m.subs[ch] = struct{}{}
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		delete(m.subs, ch)
		close(ch)
		m.mu.Unlock()
	}
}

// Supervisor manages the lifecycle of SLAPI, SCS, Admin UI, and Forge UI.
type Supervisor struct {
	mu       sync.RWMutex
	cfg      *config.MiloConfig
	kr       *tinkcrypto.Keyring
	services map[string]*managedService
	order    []string
}

func New(cfg *config.MiloConfig, kr *tinkcrypto.Keyring) *Supervisor {
	order := []string{"slapi", "scs", "admin", "forge"}
	svcs := make(map[string]*managedService, len(order))
	for _, name := range order {
		svcs[name] = newManagedService(name)
	}
	return &Supervisor{
		cfg:      cfg,
		kr:       kr,
		services: svcs,
		order:    order,
	}
}

func (s *Supervisor) UpdateConfig(cfg *config.MiloConfig) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
}

func (s *Supervisor) Config() *config.MiloConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Supervisor) List() []ServiceStatus {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	out := make([]ServiceStatus, 0, len(s.order))
	for _, name := range s.order {
		out = append(out, s.statusFor(name, cfg))
	}
	return out
}

func (s *Supervisor) Status(name string) (ServiceStatus, error) {
	if _, ok := s.services[name]; !ok {
		return ServiceStatus{}, fmt.Errorf("unknown service %q", name)
	}
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	return s.statusFor(name, cfg), nil
}

func (s *Supervisor) statusFor(name string, cfg *config.MiloConfig) ServiceStatus {
	m := s.services[name]
	m.mu.Lock()
	defer m.mu.Unlock()

	enabled, addr := serviceMeta(name, cfg)
	if m.address != "" {
		addr = m.address
	}
	return ServiceStatus{
		Name:         name,
		Enabled:      enabled,
		State:        m.state,
		PID:          m.pid,
		Address:      addr,
		Command:      m.cmdDisplay,
		StartedAt:    m.startedAt,
		StoppedAt:    m.stoppedAt,
		LastExitCode: m.lastExitCode,
		LastError:    m.lastError,
	}
}

func serviceMeta(name string, cfg *config.MiloConfig) (enabled bool, addr string) {
	switch name {
	case "slapi":
		return cfg.Services.SLAPI.Enabled, fmt.Sprintf("https://%s:%d", cfg.Services.SLAPI.Host, cfg.Services.SLAPI.Port)
	case "scs":
		return cfg.Services.SCS.Enabled, fmt.Sprintf("%s:%d", cfg.Services.SCS.Host, cfg.Services.SCS.Port)
	case "admin":
		return cfg.Services.Admin.Enabled, fmt.Sprintf("http://127.0.0.1:%d", cfg.Services.Admin.Port)
	case "forge":
		return cfg.Services.Forge.Enabled, fmt.Sprintf("http://127.0.0.1:%d", cfg.Services.Forge.Port)
	default:
		return false, ""
	}
}

// Start launches the named service if it is not already running.
func (s *Supervisor) Start(name string) error {
	m, ok := s.services[name]
	if !ok {
		return fmt.Errorf("unknown service %q", name)
	}

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	m.mu.Lock()
	if m.state == StateRunning || m.state == StateStarting {
		m.mu.Unlock()
		return nil
	}
	m.state = StateStarting
	m.lastError = ""
	m.mu.Unlock()

	cmd, addr, err := s.buildCommand(name, cfg)
	if err != nil {
		m.mu.Lock()
		m.state = StateFailed
		m.lastError = err.Error()
		m.mu.Unlock()
		m.appendLog("system", "failed to prepare command: "+err.Error())
		return err
	}

	// Put child in its own process group so Stop kills the entire tree.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return s.failStart(m, fmt.Errorf("stdout pipe: %w", err))
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return s.failStart(m, fmt.Errorf("stderr pipe: %w", err))
	}

	if err := os.MkdirAll(cfg.LogsDir(), 0o755); err == nil {
		lf, lerr := os.OpenFile(filepath.Join(cfg.LogsDir(), name+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if lerr == nil {
			m.mu.Lock()
			if m.logFile != nil {
				_ = m.logFile.Close()
			}
			m.logFile = lf
			m.mu.Unlock()
		}
	}

	if err := cmd.Start(); err != nil {
		return s.failStart(m, fmt.Errorf("start %s: %w", name, err))
	}

	now := time.Now().UTC()
	doneCh := make(chan struct{})

	m.mu.Lock()
	m.cmd = cmd
	m.pid = cmd.Process.Pid
	m.address = addr
	m.cmdDisplay = cmd.String()
	m.startedAt = &now
	m.stoppedAt = nil
	m.lastExitCode = nil
	m.lastError = ""
	m.state = StateRunning
	m.doneCh = doneCh
	m.mu.Unlock()

	m.appendLog("system", fmt.Sprintf("started %s (pid=%d): %s", name, cmd.Process.Pid, cmd.String()))

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		streamPipe(m, "stdout", stdout)
	}()
	go func() {
		defer wg.Done()
		streamPipe(m, "stderr", stderr)
	}()

	go func() {
		wg.Wait()
		waitErr := cmd.Wait()
		exitCode := 0
		if waitErr != nil {
			var ee *exec.ExitError
			if errors.As(waitErr, &ee) {
				exitCode = ee.ExitCode()
			} else {
				exitCode = -1
			}
		}
		stoppedAt := time.Now().UTC()

		m.mu.Lock()
		wasStopping := m.state == StateStopped
		m.cmd = nil
		m.pid = 0
		m.stoppedAt = &stoppedAt
		m.lastExitCode = &exitCode
		if !wasStopping {
			if waitErr != nil {
				m.state = StateFailed
				m.lastError = waitErr.Error()
			} else {
				m.state = StateStopped
			}
		}
		m.mu.Unlock()

		m.appendLog("system", fmt.Sprintf("exited %s (code=%d)", name, exitCode))
		close(doneCh)
	}()

	return nil
}

func (s *Supervisor) failStart(m *managedService, err error) error {
	m.mu.Lock()
	m.state = StateFailed
	m.lastError = err.Error()
	m.mu.Unlock()
	m.appendLog("system", err.Error())
	return err
}

func streamPipe(m *managedService, stream string, r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		m.appendLog(stream, sc.Text())
	}
}

// Stop gracefully stops the named service (SIGTERM to process group, then SIGKILL after 8s).
func (s *Supervisor) Stop(name string) error {
	m, ok := s.services[name]
	if !ok {
		return fmt.Errorf("unknown service %q", name)
	}

	m.mu.Lock()
	if m.cmd == nil || m.pid == 0 {
		m.state = StateStopped
		m.mu.Unlock()
		return nil
	}
	pid := m.pid
	doneCh := m.doneCh
	m.state = StateStopped
	m.mu.Unlock()

	m.appendLog("system", fmt.Sprintf("stopping %s (pid=%d)", name, pid))
	_ = syscall.Kill(-pid, syscall.SIGTERM)

	select {
	case <-doneCh:
		return nil
	case <-time.After(8 * time.Second):
		m.appendLog("system", fmt.Sprintf("force killing %s (pid=%d)", name, pid))
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		<-doneCh
		return nil
	}
}

func (s *Supervisor) Restart(name string) error {
	if err := s.Stop(name); err != nil {
		return err
	}
	return s.Start(name)
}

func (s *Supervisor) StartEnabled() map[string]error {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	errs := make(map[string]error)
	for _, name := range s.order {
		enabled, _ := serviceMeta(name, cfg)
		if !enabled {
			continue
		}
		if err := s.Start(name); err != nil {
			errs[name] = err
		}
	}
	return errs
}

func (s *Supervisor) StopAll() {
	for i := len(s.order) - 1; i >= 0; i-- {
		_ = s.Stop(s.order[i])
	}
}

func (s *Supervisor) Logs(name string, limit int) ([]LogEntry, error) {
	m, ok := s.services[name]
	if !ok {
		return nil, fmt.Errorf("unknown service %q", name)
	}
	return m.recentLogs(limit), nil
}

func (s *Supervisor) SubscribeLogs(name string) (chan LogEntry, func(), error) {
	m, ok := s.services[name]
	if !ok {
		return nil, nil, fmt.Errorf("unknown service %q", name)
	}
	ch, unsub := m.subscribe()
	return ch, unsub, nil
}

func (s *Supervisor) buildCommand(name string, cfg *config.MiloConfig) (*exec.Cmd, string, error) {
	switch name {
	case "slapi":
		if err := config.GenerateMononokeConfig(cfg); err != nil {
			return nil, "", fmt.Errorf("generate mononoke config: %w", err)
		}
		ca := cfg.EffectiveTLSCA()
		caKey := cfg.EffectiveTLSCAKey()
		cert := cfg.EffectiveTLSCert()
		key := cfg.EffectiveTLSKey()
		if err := certs.EnsureDevCerts(s.kr, ca, caKey, cert, key); err != nil {
			return nil, "", fmt.Errorf("ensure TLS certs: %w", err)
		}
		listen := fmt.Sprintf("%s:%d", cfg.Services.SLAPI.Host, cfg.Services.SLAPI.Port)
		args := []string{
			"--config", cfg.MononokeConfigDir(),
			"--deployment", cfg.DeploymentName,
			"--local-configerator-path", cfg.LocalConfigeratorDir(),
			"--just-knobs-config-path", "just_knobs.json",
			"--cache-mode", "disabled",
			"--listening-host-port", listen,
			"--tls-ca", ca,
			"--tls-certificate", cert,
			"--tls-private-key", key,
			"--disable-bookmark-cache-warming",
		}
		if _, err := os.Stat(cfg.ACLFilePath()); err == nil {
			args = append(args, "--acl-file", cfg.ACLFilePath())
		}
		if cfg.Services.SLAPI.ReadOnly {
			args = append(args, "--readonly")
		}
		cmd := exec.Command(cfg.Binaries.Mononoke, args...)
		cmd.Env = append(os.Environ(), "RUST_LOG=info,repo_factory=warn,warm_bookmarks_cache=warn")
		return cmd, "https://" + listen, nil

	case "scs":
		if err := config.GenerateMononokeConfig(cfg); err != nil {
			return nil, "", fmt.Errorf("generate mononoke config: %w", err)
		}
		args := []string{
			"--config", cfg.MononokeConfigDir(),
			"--deployment", cfg.DeploymentName,
			"--local-configerator-path", cfg.LocalConfigeratorDir(),
			"--just-knobs-config-path", "just_knobs.json",
			"--cache-mode", "disabled",
			"--host", cfg.Services.SCS.Host,
			"--port", strconv.Itoa(cfg.Services.SCS.Port),
			"--disable-bookmark-cache-warming",
			"--disable-async-requests",
		}
		cmd := exec.Command(cfg.Binaries.SCSServer, args...)
		cmd.Env = append(os.Environ(), "RUST_LOG=info,repo_factory=warn,warm_bookmarks_cache=warn")
		return cmd, fmt.Sprintf("%s:%d", cfg.Services.SCS.Host, cfg.Services.SCS.Port), nil

	case "admin":
		return buildWebUICommand(cfg.Services.Admin, cfg.ListenAddr)

	case "forge":
		return buildWebUICommand(cfg.Services.Forge, cfg.ListenAddr)

	default:
		return nil, "", fmt.Errorf("unknown service %q", name)
	}
}

func buildWebUICommand(ui config.WebUIConfig, apiAddr string) (*exec.Cmd, string, error) {
	if ui.Dir == "" {
		return nil, "", fmt.Errorf("web UI dir is not configured")
	}
	if st, err := os.Stat(ui.Dir); err != nil || !st.IsDir() {
		return nil, "", fmt.Errorf("web UI dir %q does not exist yet", ui.Dir)
	}
	shellCmd := ui.Command
	if shellCmd == "" {
		shellCmd = fmt.Sprintf("npm run dev -- --port %d --host 127.0.0.1", ui.Port)
	}
	cmd := exec.Command("sh", "-c", shellCmd)
	cmd.Dir = ui.Dir
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("MILO_API_URL=http://%s", apiAddr),
		fmt.Sprintf("PUBLIC_MILO_API_URL=http://%s", apiAddr),
	)
	return cmd, fmt.Sprintf("http://127.0.0.1:%d", ui.Port), nil
}
