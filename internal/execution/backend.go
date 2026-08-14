package execution

import (
	"context"
	"io"
	"time"

	"github.com/ygmrs/skillwire/internal/domain"
)

// Backend coordinates command execution. A backend is not automatically a
// sandbox; each implementation must document its isolation guarantees.
type Backend interface {
	Name() string
	Prepare(context.Context, Request) (Environment, error)
	Execute(context.Context, Environment, domain.Command) (<-chan Event, error)
	Cleanup(context.Context, Environment) error
}

type Request struct {
	RepositoryRoot string
	Component      string
	WorkingDir     string
	Environment    domain.EnvironmentID
	Policy         domain.ExecutionPolicy
}

type Environment struct {
	ID         string
	WorkingDir string
	Variables  map[string]string
	Metadata   map[string]string
}

type EventType string

const (
	EventStarted EventType = "started"
	EventStdout  EventType = "stdout"
	EventStderr  EventType = "stderr"
	EventExited  EventType = "exited"
	EventFailed  EventType = "failed"
)

type Event struct {
	Type          EventType
	Timestamp     time.Time
	Data          []byte
	Truncated     bool
	CapturedBytes int
	TotalBytes    int64
	ExitCode      *int
	Err           error
}

// StreamWriter is a future-facing seam used by local and remote backends to
// publish execution events without coupling them to a terminal UI.
type StreamWriter interface {
	WriteEvent(Event) error
}

var _ io.Writer = writerAdapter{}

type writerAdapter struct{ write func([]byte) (int, error) }

func (w writerAdapter) Write(p []byte) (int, error) { return w.write(p) }
