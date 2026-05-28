//go:build linux

package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// CheckNativeSandboxAvailable verifies that Linux native sandbox dependencies are accessible.
func CheckNativeSandboxAvailable(ctx context.Context) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("native sandbox requires linux")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := exec.LookPath("unshare"); err != nil {
		return fmt.Errorf("unshare not available: %w", err)
	}
	if _, err := exec.LookPath("mount"); err != nil {
		return fmt.Errorf("mount not available: %w", err)
	}
	if _, err := exec.LookPath("chroot"); err != nil {
		return fmt.Errorf("chroot not available: %w", err)
	}
	// Smoke test: ask unshare to report a user namespace and exit.
	out, err := exec.CommandContext(ctx, "unshare", "-Ur", "sh", "-c", "id -u >/dev/null").CombinedOutput()
	if err != nil {
		return fmt.Errorf("native sandbox unavailable: %w (output: %s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// NativeSandbox is a Linux native sandbox backed by user + mount namespaces.
type NativeSandbox struct {
	id        string
	rootDir   string
	workspace string
	config    Config
	createdAt time.Time
	lastUsed  time.Time
	mu        sync.Mutex
}

// newNativeSandbox creates a persistent sandbox root directory.
func newNativeSandbox(ctx context.Context, name string, cfg Config, workspace string) (*NativeSandbox, error) {
	base := cfg.RuntimeDir
	if base == "" {
		base = filepath.Join(os.TempDir(), "goclaw-native-sbx")
	}
	if err := os.MkdirAll(base, 0755); err != nil {
		return nil, fmt.Errorf("create sandbox base: %w", err)
	}
	rootDir := filepath.Join(base, sanitizeKey(name))
	if err := os.MkdirAll(rootDir, 0755); err != nil {
		return nil, fmt.Errorf("create sandbox root: %w", err)
	}

	for _, p := range []string{
		"bin", "lib", "lib64", "usr/bin", "usr/lib", "usr/lib64", "usr/share",
		"usr/local/bin", "usr/local/lib", "etc", "dev", "proc", "tmp", "run",
		"home/sandbox", "workspace", "app/data/.runtime",
	} {
		if err := os.MkdirAll(filepath.Join(rootDir, p), 0755); err != nil {
			return nil, fmt.Errorf("create sandbox dir %q: %w", p, err)
		}
	}

	now := time.Now()
	return &NativeSandbox{
		id:        name,
		rootDir:   rootDir,
		workspace: workspace,
		config:    cfg,
		createdAt: now,
		lastUsed:  now,
	}, nil
}

// NativeManager manages Linux native sandbox instances by scope.
type NativeManager struct {
	cfg       Config
	sandboxes map[string]*NativeSandbox
	mu        sync.Mutex
	stopCh    chan struct{}
}

// NewNativeManager creates a manager for native Linux sandboxes.
func NewNativeManager(cfg Config) *NativeManager {
	m := &NativeManager{
		cfg:       cfg,
		sandboxes: make(map[string]*NativeSandbox),
		stopCh:    make(chan struct{}),
	}
	if m.cfg.Workdir == "" {
		m.cfg.Workdir = DefaultContainerWorkdir
	}
	if m.cfg.Scope == "" {
		m.cfg.Scope = ScopeSession
	}
	return m
}

func (m *NativeManager) Get(ctx context.Context, key string, workspace string, cfgOverride *Config) (Sandbox, error) {
	if runtime.GOOS != "linux" {
		return nil, ErrSandboxDisabled
	}
	m.mu.Lock()
	if sb, ok := m.sandboxes[key]; ok {
		sb.mu.Lock()
		sb.lastUsed = time.Now()
		sb.mu.Unlock()
		m.mu.Unlock()
		return sb, nil
	}
	m.mu.Unlock()

	cfg := m.cfg
	cfg.Mode = ModeAll
	cfg.NetworkEnabled = true
	_ = cfgOverride

	sb, err := newNativeSandbox(ctx, sanitizeKey(key), cfg, workspace)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.sandboxes[key] = sb
	m.mu.Unlock()
	slog.Info("native sandbox created", "id", sb.id, "root", sb.rootDir, "workspace", workspace)
	return sb, nil
}

func (m *NativeManager) Release(ctx context.Context, key string) error {
	m.mu.Lock()
	sb, ok := m.sandboxes[key]
	if ok {
		delete(m.sandboxes, key)
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	return sb.Destroy(ctx)
}

func (m *NativeManager) ReleaseAll(ctx context.Context) error {
	m.mu.Lock()
	sbs := make(map[string]*NativeSandbox, len(m.sandboxes))
	maps.Copy(sbs, m.sandboxes)
	m.sandboxes = make(map[string]*NativeSandbox)
	m.mu.Unlock()

	var errs []string
	for key, sb := range sbs {
		if err := sb.Destroy(ctx); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", key, err))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf(strings.Join(errs, "; "))
	}
	return nil
}

func (m *NativeManager) Stop() { closeOnce(m.stopCh) }

func (m *NativeManager) Stats() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	containers := make(map[string]string, len(m.sandboxes))
	for key, sb := range m.sandboxes {
		containers[key] = sb.id
	}
	return map[string]any{
		"mode":       string(m.cfg.Mode),
		"scope":      string(m.cfg.Scope),
		"active":     len(m.sandboxes),
		"containers": containers,
	}
}

func (s *NativeSandbox) Exec(ctx context.Context, command []string, workDir string, opts ...ExecOption) (*ExecResult, error) {
	s.mu.Lock()
	s.lastUsed = time.Now()
	cfg := s.config
	rootDir := s.rootDir
	workspace := s.workspace
	s.mu.Unlock()

	execCtx, cancel := context.WithTimeout(ctx, time.Duration(max(cfg.TimeoutSec, 5*60))*time.Second)
	defer cancel()

	o := ApplyExecOpts(opts)
	if workDir == "" {
		workDir = cfg.ContainerWorkdir()
	}
	if workDir == "" {
		workDir = DefaultContainerWorkdir
	}

	commandStr := shellJoin(command)
	script := nativeSandboxScript()
	cmd := exec.CommandContext(execCtx, "unshare", nativeSandboxArgs()...)
	cmd.Args = append(cmd.Args, "sh", "-lc", script)
	cmd.Env = append(os.Environ(),
		"GOCLAW_SB_ROOT="+rootDir,
		"GOCLAW_SB_WORKSPACE="+workspace,
		"GOCLAW_SB_WORKDIR="+workDir,
		"GOCLAW_SB_RUNTIME_DIR="+cfg.RuntimeDir,
		"GOCLAW_SB_WORKSPACE_ACCESS="+string(cfg.WorkspaceAccess),
		"GOCLAW_SB_COMMAND="+commandStr,
	)
	for k, v := range cfg.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	for k, v := range o.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if len(o.Stdin) > 0 {
		cmd.Stdin = bytes.NewReader(o.Stdin)
	}

	var stdout, stderr limitedBuffer
	maxOut := cfg.MaxOutputBytes
	if maxOut <= 0 {
		maxOut = 1 << 20
	}
	stdout.max = maxOut
	stderr.max = maxOut
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return nil, fmt.Errorf("native sandbox exec: %w", err)
		}
	}
	return &ExecResult{ExitCode: exitCode, Stdout: stdout.String(), Stderr: stderr.String()}, nil
}

func (s *NativeSandbox) Destroy(ctx context.Context) error {
	if s.rootDir == "" {
		return nil
	}
	if err := os.RemoveAll(s.rootDir); err != nil {
		return err
	}
	return nil
}

func (s *NativeSandbox) ID() string { return s.id }

func nativeSandboxArgs() []string {
	return []string{"-Urmpf"}
}

func nativeSandboxScript() string {
	return `
set -eu

root="${GOCLAW_SB_ROOT}"
workspace="${GOCLAW_SB_WORKSPACE}"
workdir="${GOCLAW_SB_WORKDIR:-/workspace}"
runtime_dir="${GOCLAW_SB_RUNTIME_DIR:-}"
workspace_access="${GOCLAW_SB_WORKSPACE_ACCESS:-rw}"
cmd="${GOCLAW_SB_COMMAND}"

bind_ro() {
	src="$1"
	dst="$2"
	if [ -e "$src" ]; then
		mkdir -p "$dst"
		mount --bind "$src" "$dst"
		mount -o remount,ro,bind "$dst"
	fi
}

bind_rw() {
	src="$1"
	dst="$2"
	if [ -e "$src" ]; then
		mkdir -p "$dst"
		mount --bind "$src" "$dst"
	fi
}

mount --make-rprivate / || true

mkdir -p "$root"/bin "$root"/lib "$root"/lib64 "$root"/usr/bin "$root"/usr/lib "$root"/usr/lib64 "$root"/usr/share "$root"/usr/local/bin "$root"/usr/local/lib "$root"/etc "$root"/dev "$root"/proc "$root"/tmp "$root"/run "$root"/home/sandbox "$root"/workspace "$root"/app/data/.runtime

bind_ro /bin "$root/bin"
bind_ro /usr/bin "$root/usr/bin"
bind_ro /usr/lib "$root/usr/lib"
bind_ro /usr/lib64 "$root/usr/lib64"
bind_ro /usr/share "$root/usr/share"
bind_ro /lib "$root/lib"
bind_ro /lib64 "$root/lib64"

bind_rw /etc/ssl "$root/etc/ssl"
bind_rw /etc/ca-certificates "$root/etc/ca-certificates"
bind_rw /etc/nsswitch.conf "$root/etc/nsswitch.conf"
bind_rw /etc/hosts "$root/etc/hosts"
bind_rw /etc/resolv.conf "$root/etc/resolv.conf"

bind_rw /dev/null "$root/dev/null"
bind_rw /dev/zero "$root/dev/zero"
bind_rw /dev/random "$root/dev/random"
bind_rw /dev/urandom "$root/dev/urandom"

mount -t proc proc "$root/proc"
mount -t tmpfs tmpfs "$root/tmp"
mount -t tmpfs tmpfs "$root/run"

if [ -n "$runtime_dir" ]; then
	mkdir -p "$runtime_dir"
	mount --bind "$runtime_dir" "$root/app/data/.runtime"
fi

if [ "$workspace_access" != "none" ] && [ -n "$workspace" ]; then
	mkdir -p "$workspace"
	mount --bind "$workspace" "$root/workspace"
	if [ "$workspace_access" = "ro" ]; then
		mount -o remount,ro,bind "$root/workspace"
	fi
fi

cd "$root"
export HOME=/home/sandbox
exec chroot "$root" /bin/sh -lc "cd \"$workdir\" && exec /bin/sh -lc \"$cmd\""
`
}

func shellJoin(args []string) string {
	if len(args) == 0 {
		return ""
	}
	quoted := make([]string, 0, len(args))
	for _, a := range args {
		quoted = append(quoted, shellQuote(a))
	}
	return strings.Join(quoted, " ")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func closeOnce(ch chan struct{}) {
	defer func() { recover() }()
	close(ch)
}
