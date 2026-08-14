package execution

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ygmrs/skillwire/internal/domain"
)

// LocalBackend executes command vectors directly on the host. It provides
// process control, an explicit working directory, a filtered environment,
// cancellation and bounded output capture. It provides NO sandbox isolation.
type LocalBackend struct{}

// localPipeWaitDelay bounds the extra time os/exec may spend waiting for
// stdout/stderr copy goroutines after the direct child exits or is cancelled.
const localPipeWaitDelay = 250 * time.Millisecond

// localCaptureLimit bounds each captured stream. Repository-defined commands
// are untrusted with respect to output volume, so verification cannot retain
// unbounded stdout/stderr in memory.
const localCaptureLimit = 1 << 20 // 1 MiB per stream

func (LocalBackend) Name() string { return "local" }

func (LocalBackend) Prepare(ctx context.Context, req Request) (Environment, error) {
	_ = ctx
	root, err := filepath.Abs(req.RepositoryRoot)
	if err != nil {
		return Environment{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return Environment{}, fmt.Errorf("repository root: %w", err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return Environment{}, fmt.Errorf("repository root: %w", err)
	}
	if !rootInfo.IsDir() {
		return Environment{}, fmt.Errorf("repository root is not a directory")
	}

	workingRel := strings.TrimSpace(req.WorkingDir)
	if workingRel == "" {
		workingRel = "."
	}
	if filepath.IsAbs(filepath.FromSlash(workingRel)) {
		return Environment{}, fmt.Errorf("working directory must be repository-relative")
	}
	working := filepath.Join(root, filepath.FromSlash(workingRel))
	working, err = filepath.Abs(working)
	if err != nil {
		return Environment{}, err
	}
	working, err = filepath.EvalSymlinks(working)
	if err != nil {
		return Environment{}, fmt.Errorf("working directory: %w", err)
	}
	if !pathContained(root, working) {
		return Environment{}, fmt.Errorf("working directory escapes repository root after resolving symlinks")
	}
	info, err := os.Stat(working)
	if err != nil {
		return Environment{}, fmt.Errorf("working directory: %w", err)
	}
	if !info.IsDir() {
		return Environment{}, fmt.Errorf("working directory is not a directory")
	}
	return Environment{ID: fmt.Sprintf("local-%d", time.Now().UnixNano()), WorkingDir: working, Variables: filteredEnvironment(), Metadata: map[string]string{"isolation": "none", "goos": runtime.GOOS, "outputCaptureLimitBytes": fmt.Sprintf("%d", localCaptureLimit)}}, nil
}

func pathContained(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func (LocalBackend) Execute(ctx context.Context, env Environment, command domain.Command) (<-chan Event, error) {
	if strings.TrimSpace(command.Executable) == "" {
		return nil, fmt.Errorf("empty executable")
	}
	ch := make(chan Event, 8)
	go func() {
		defer close(ch)
		started := time.Now()
		ch <- Event{Type: EventStarted, Timestamp: started}
		cmd := exec.CommandContext(ctx, command.Executable, command.Arguments...)
		cmd.WaitDelay = localPipeWaitDelay
		cmd.Dir = env.WorkingDir
		cmd.Env = environmentSlice(env.Variables)
		stdout := newBoundedCapture(localCaptureLimit)
		stderr := newBoundedCapture(localCaptureLimit)
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		err := cmd.Run()
		if data, truncated, total := stdout.snapshot(); len(data) > 0 || truncated {
			ch <- Event{Type: EventStdout, Timestamp: time.Now(), Data: data, Truncated: truncated, CapturedBytes: len(data), TotalBytes: total}
		}
		if data, truncated, total := stderr.snapshot(); len(data) > 0 || truncated {
			ch <- Event{Type: EventStderr, Timestamp: time.Now(), Data: data, Truncated: truncated, CapturedBytes: len(data), TotalBytes: total}
		}
		exitCode := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				exitCode = ee.ExitCode()
				ch <- Event{Type: EventExited, Timestamp: time.Now(), ExitCode: &exitCode, Err: err}
				return
			}
			exitCode = -1
			ch <- Event{Type: EventFailed, Timestamp: time.Now(), ExitCode: &exitCode, Err: err}
			return
		}
		ch <- Event{Type: EventExited, Timestamp: time.Now(), ExitCode: &exitCode}
	}()
	return ch, nil
}

func (LocalBackend) Cleanup(context.Context, Environment) error { return nil }

type boundedCapture struct {
	mu        sync.Mutex
	limit     int
	data      []byte
	total     int64
	truncated bool
}

func newBoundedCapture(limit int) *boundedCapture {
	return &boundedCapture{limit: limit, data: make([]byte, 0, limit)}
}

func (b *boundedCapture) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.total += int64(len(p))
	remaining := b.limit - len(b.data)
	if remaining > 0 {
		n := len(p)
		if n > remaining {
			n = remaining
		}
		b.data = append(b.data, p[:n]...)
	}
	if b.total > int64(b.limit) {
		b.truncated = true
	}
	// Always report the full write as consumed so a noisy child cannot block on
	// capture truncation.
	return len(p), nil
}

func (b *boundedCapture) snapshot() ([]byte, bool, int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.data...), b.truncated, b.total
}

var allowedEnv = map[string]struct{}{
	"PATH": {}, "HOME": {}, "USER": {}, "LOGNAME": {}, "SHELL": {}, "TMPDIR": {}, "TMP": {}, "TEMP": {},
	"LANG": {}, "TERM": {}, "COLORTERM": {}, "NO_COLOR": {}, "FORCE_COLOR": {},
	"SYSTEMROOT": {}, "WINDIR": {}, "COMSPEC": {}, "PATHEXT": {}, "APPDATA": {}, "LOCALAPPDATA": {}, "USERPROFILE": {},
	"GOPATH": {}, "GOROOT": {}, "GOMODCACHE": {}, "GOCACHE": {}, "CARGO_HOME": {}, "RUSTUP_HOME": {},
	"VIRTUAL_ENV": {}, "UV_CACHE_DIR": {}, "POETRY_CACHE_DIR": {}, "NPM_CONFIG_CACHE": {}, "PNPM_HOME": {},
}

func filteredEnvironment() map[string]string {
	result := map[string]string{}
	for _, entry := range os.Environ() {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		_, explicit := allowedEnv[strings.ToUpper(k)]
		if explicit || strings.HasPrefix(k, "LC_") {
			result[k] = v
		}
	}
	return result
}
func environmentSlice(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+values[k])
	}
	return out
}
