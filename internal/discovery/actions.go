package discovery

import (
	"bufio"
	"os"
	"strings"
)

type actionStep struct {
	Run              string
	WorkingDirectory string
	SourceLine       int
}

// parseGitHubActions extracts simple run steps and their working directory.
// Complex or multiline shell bodies are ignored here and remain repository
// evidence; they are never converted to an executable SkillWire command.
func parseGitHubActions(path string) ([]actionStep, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var steps []actionStep
	var current *actionStep
	flush := func() {
		if current != nil && strings.TrimSpace(current.Run) != "" {
			steps = append(steps, *current)
		}
		current = nil
	}
	s := bufio.NewScanner(file)
	lineNo := 0
	for s.Scan() {
		lineNo++
		trim := strings.TrimSpace(s.Text())
		if strings.HasPrefix(trim, "- ") {
			flush()
			current = &actionStep{SourceLine: lineNo}
			trim = strings.TrimSpace(strings.TrimPrefix(trim, "- "))
		}
		if current == nil {
			continue
		}
		if strings.HasPrefix(trim, "run:") {
			run := strings.TrimSpace(strings.TrimPrefix(trim, "run:"))
			if run == "|" || run == ">" || run == "|-" || run == ">-" {
				current.Run = ""
				continue
			}
			current.Run = strings.Trim(run, "\"")
			if current.SourceLine == 0 {
				current.SourceLine = lineNo
			}
			continue
		}
		if strings.HasPrefix(trim, "working-directory:") {
			current.WorkingDirectory = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trim, "working-directory:")), "'\"")
			continue
		}
	}
	flush()
	return steps, s.Err()
}
