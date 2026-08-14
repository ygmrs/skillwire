package execution

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/project"
)

type VerificationResult struct {
	Status           domain.VerificationStatus `json:"status"`
	ExitCode         int                       `json:"exitCode"`
	Duration         time.Duration             `json:"duration"`
	Stdout           string                    `json:"stdout,omitempty"`
	Stderr           string                    `json:"stderr,omitempty"`
	StdoutTruncated  bool                      `json:"stdoutTruncated,omitempty"`
	StderrTruncated  bool                      `json:"stderrTruncated,omitempty"`
	StdoutTotalBytes int64                     `json:"stdoutTotalBytes,omitempty"`
	StderrTotalBytes int64                     `json:"stderrTotalBytes,omitempty"`
	Err              error                     `json:"-"`
}

func Verify(ctx context.Context, backend Backend, root string, capability domain.RepositoryCapability) (VerificationResult, error) {
	if capability.Resolution.Status != domain.ResolutionResolved || capability.Resolution.Selected == nil {
		return VerificationResult{}, fmt.Errorf("capability is %s, not executable", capability.Resolution.Status)
	}
	if HasUnboundRequiredInputs(capability) {
		return VerificationResult{}, fmt.Errorf("capability requires concrete inputs before execution")
	}
	timeout := time.Duration(capability.Execution.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	env, err := backend.Prepare(ctx, Request{RepositoryRoot: root, Component: capability.Metadata.Component, WorkingDir: capability.Resolution.Selected.WorkingDirectory, Environment: capability.Metadata.Environment, Policy: capability.Execution})
	if err != nil {
		return VerificationResult{}, err
	}
	defer backend.Cleanup(context.Background(), env)
	started := time.Now()
	events, err := backend.Execute(ctx, env, capability.Resolution.Selected.Command)
	if err != nil {
		return VerificationResult{}, err
	}
	result := VerificationResult{Status: domain.VerificationFailed, ExitCode: -1}
	var out, errout strings.Builder
	for event := range events {
		switch event.Type {
		case EventStdout:
			out.Write(event.Data)
			result.StdoutTruncated = result.StdoutTruncated || event.Truncated
			if event.TotalBytes > result.StdoutTotalBytes {
				result.StdoutTotalBytes = event.TotalBytes
			}
		case EventStderr:
			errout.Write(event.Data)
			result.StderrTruncated = result.StderrTruncated || event.Truncated
			if event.TotalBytes > result.StderrTotalBytes {
				result.StderrTotalBytes = event.TotalBytes
			}
		case EventExited, EventFailed:
			if event.ExitCode != nil {
				result.ExitCode = *event.ExitCode
			}
			if event.Err != nil {
				result.Err = event.Err
			}
		}
	}
	result.Duration = time.Since(started)
	result.Stdout = out.String()
	result.Stderr = errout.String()
	if result.ExitCode == 0 {
		result.Status = domain.VerificationVerified
	}
	return result, nil
}

func RequiresConcreteInputs(capability domain.RepositoryCapability) bool {
	for _, spec := range capability.Inputs {
		if spec.Required {
			return true
		}
	}
	return false
}

func HasUnboundRequiredInputs(capability domain.RepositoryCapability) bool {
	if capability.Resolution.Selected == nil {
		return false
	}
	vector := capability.Resolution.Selected.Command.Vector()
	for name, spec := range capability.Inputs {
		if !spec.Required {
			continue
		}
		placeholder := "{{" + name + "}}"
		for _, part := range vector {
			if strings.Contains(part, placeholder) {
				return true
			}
		}
	}
	return false
}

func Record(root string, result VerificationResult, repositoryFingerprint domain.Fingerprint, backend string, reason string) domain.VerificationRecord {
	now := time.Now().UTC()
	exit := result.ExitCode
	record := domain.VerificationRecord{Status: result.Status, RepositoryFingerprint: &repositoryFingerprint, VerifiedAt: &now, Backend: backend, ExitCode: &exit, DurationMilliseconds: result.Duration.Milliseconds(), Reason: reason}
	if commit := gitCommit(root); commit != "" {
		record.RepositoryCommit = commit
	}
	return record
}

func gitCommit(root string) string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	data, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func WriteRunLog(root string, capability domain.RepositoryCapability, result VerificationResult) error {
	layout := project.NewLayout(root)
	if err := os.MkdirAll(layout.Runs, 0o755); err != nil {
		return err
	}
	safe := strings.NewReplacer("/", "-", ".", "-", ":", "-").Replace(string(capability.Metadata.ID) + "-" + capability.Metadata.Component + "-" + string(capability.Metadata.Environment))
	name := time.Now().UTC().Format("20060102T150405.000000000Z") + "-" + safe + ".json"
	payload := map[string]any{"capability": capability.Metadata, "resolution": capability.Resolution.Selected, "backend": "local", "isolation": "none", "exitCode": result.ExitCode, "durationMilliseconds": result.Duration.Milliseconds(), "stdout": result.Stdout, "stderr": result.Stderr, "stdoutTruncated": result.StdoutTruncated, "stderrTruncated": result.StderrTruncated, "stdoutTotalBytes": result.StdoutTotalBytes, "stderrTotalBytes": result.StderrTotalBytes}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(layout.Runs, name), data, 0o600)
}
