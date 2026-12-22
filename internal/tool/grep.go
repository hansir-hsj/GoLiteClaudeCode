package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func runGrep(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
		Glob    string `json:"glob"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if in.Pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}
	if in.Path == "" {
		in.Path = "."
	}

	// --max-count 是「每个文件」的上限，总条数下面再截
	args := []string{
		"--line-number",
		"--no-heading",
		"--color=never",
		"--hidden",
		"--glob", "!.git/**",
		"--max-count", "20",
	}
	if in.Glob != "" {
		args = append(args, "--glob", in.Glob)
	}
	args = append(args, "--", in.Pattern, in.Path)

	cmd := exec.CommandContext(ctx, "rg", args...)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return string(out), fmt.Errorf("command canceled")
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return "no matches", nil
		}
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("rg (ripgrep) is not installed")
		}
		return "", fmt.Errorf("grep failed: %w", err)
	}

	const maxMatches = 100
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return "no matches", nil
	}
	if len(lines) > maxMatches {
		lines = append(lines[:maxMatches], fmt.Sprintf("... (%d more matches)", len(lines)-maxMatches))
	}

	return strings.Join(lines, "\n"), nil
}
