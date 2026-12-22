package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func runFind(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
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

	args := []string{
		"--color=never",
		"--hidden",
		"--exclude", ".git",
		"--glob",
		"--max-results", "200",
	}
	// 带 "/" 时按整条路径匹配；不带时 "*.go" 能匹配任意深度的文件名。
	if strings.Contains(in.Pattern, "/") {
		args = append(args, "--full-path")
	}
	args = append(args, "--", in.Pattern, in.Path)

	cmd := exec.CommandContext(ctx, "fd", args...)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return string(out), fmt.Errorf("command canceled")
	}
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("fd is not installed")
		}
		return "", fmt.Errorf("find failed: %w", err)
	}

	text := strings.TrimRight(string(out), "\n")
	if text == "" {
		return "no matches", nil
	}
	return text, nil
}
