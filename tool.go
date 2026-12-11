package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// Tool 是一个可被模型调用的工具：
// - Name/Description/Schema 是给模型看的“说明书”
// - Run 是真正干活的函数，入参是模型生成的原始 JSON
type Tool struct {
	Name        string
	Description string
	Schema      anthropic.ToolInputSchemaParam
	Run         func(ctx context.Context, input json.RawMessage) (string, error)
}

// 内置工具
func defaultTools() []Tool {
	return []Tool{
		{
			Name:        "read_file",
			Description: "Read a file with line numbers. Returns at most `limit` lines (default 2000), starting at `offset` (default 1). If the result ends with \"continue with offset N\", call read_file again with that offset to read the rest.",
			Schema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"file_path": map[string]any{
						"type":        "string",
						"description": "The path to the file to read",
					},
					"offset": map[string]any{
						"type":        "integer",
						"description": "Line number to start from (1-indexed). Defaults to 1.",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "Maximum number of lines to return. Defaults to 2000.",
					},
				},
				Required: []string{"file_path"},
			},
			Run: runRead,
		},
		{
			Name:        "write_file",
			Description: "Write content to a file, creating it if needed.",
			Schema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"file_path": map[string]any{
						"type":        "string",
						"description": "The path to write",
					},
					"content": map[string]any{
						"type":        "string",
						"description": "The content to write",
					},
				},
				Required: []string{"file_path", "content"},
			},
			Run: runWrite,
		},
		{
			Name:        "edit_file",
			Description: "Make precise edits to a file by exact text replacement. Each old_text must match exactly one unique, non-overlapping region. Apply multiple edits in one call.",
			Schema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"file_path": map[string]any{
						"type":        "string",
						"description": "The path to the file to edit",
					},
					"edits": map[string]any{
						"type":        "array",
						"description": "Edits to apply in order",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"old_text": map[string]any{
									"type":        "string",
									"description": "Exact text to find (must be unique in the file)",
								},
								"new_text": map[string]any{
									"type":        "string",
									"description": "Replacement text (empty string to delete)",
								},
							},
							"required": []string{"old_text", "new_text"},
						},
					},
				},
				Required: []string{"file_path", "edits"},
			},
			Run: runEdit,
		},
		{
			Name:        "list_dir",
			Description: "List files and directories in a path. Directories and with \"/\". Non-recursive. Default to the current directory.",
			Schema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Directory to list. Defaults to \".\"",
					},
				},
				Required: []string{"path"},
			},
			Run: runListDir,
		},
		{
			Name:        "grep",
			Description: "Search file contents by pattern, Returns file:line:text. Respects .gitignore and skips .git. Pattern is a regex.",
			Schema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"pattern": map[string]any{
						"type":        "string",
						"description": "Regex to search for, e.g. \"func runRead\"",
					},
					"path": map[string]any{
						"type":        "string",
						"description": "Directory or file to search. Defaults to \".\"",
					},
					"glob": map[string]any{
						"type":        "string",
						"description": "Only search files matching this glob, e.g. \"*.go\"",
					},
				},
				Required: []string{"pattern"},
			},
			Run: runGrep,
		},
		{
			Name:        "find",
			Description: "Find files by glob pattern. Returns matching paths. Respects .gitignore and skips .git. '*.go' matches at any depth; 'cmd/**/*.go' matches that path.",
			Schema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"pattern": map[string]any{
						"type":        "string",
						"description": "Glob pattern, e.g. \"*.go\" or \"cmd/**/*.go\"",
					},
					"path": map[string]any{
						"type":        "string",
						"description": "Directory to search. Defaults to \".\"",
					},
				},
				Required: []string{"pattern"},
			},
			Run: runFind,
		},
		{
			Name:        "bash",
			Description: "Run a shell command in the current directory. Returns stdout and stderr. Use for tests, git, and commands the other tools cannot do.",
			Schema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"command": map[string]any{
						"type":        "string",
						"description": "The command to run, e.g. \"go test ./...\"",
					},
					"timeout": map[string]any{
						"type":        "integer",
						"description": "Timeout in seconds. Defaults to 30.",
					},
				},
				Required: []string{"command"},
			},
			Run: runBash,
		},
	}
}

// toolDefinitions 把[]Tool 转成 API 需要的 tools 参数
func toolDefinitions(tools []Tool) []anthropic.ToolUnionParam {
	defs := make([]anthropic.ToolUnionParam, 0, len(tools))
	for _, t := range tools {
		tp := anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: t.Schema,
		}

		defs = append(defs, anthropic.ToolUnionParam{
			OfTool: &tp,
		})
	}
	return defs
}

// findTool 按名字查工具
func findTool(tools []Tool, name string) (Tool, bool) {
	for _, t := range tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

func runRead(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		FilePath string `json:"file_path"`
		Offset   int    `json:"offset"`
		Limit    int    `json:"limit"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if in.Offset <= 0 {
		in.Offset = 1
	}
	if in.Limit <= 0 {
		in.Limit = 2000
	}

	b, err := os.ReadFile(in.FilePath)
	if err != nil {
		return "", err
	}

	lines := strings.Split(string(b), "\n")
	total := len(lines)

	start := in.Offset - 1
	if start >= total {
		return "", fmt.Errorf("offset %d is past end of file (%d lines)", in.Offset, total)
	}
	end := min(start+in.Limit, total)

	var bld strings.Builder
	for i := start; i < end; i++ {
		fmt.Fprintf(&bld, "%4d | %s\n", i+1, lines[i])
	}
	if end < total {
		fmt.Fprintf(&bld, "... (%d more lines, continue with offset %d)", total-end, end+1)
	}

	return strings.TrimRight(bld.String(), "\n"), nil
}

func runWrite(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		FilePath string `json:"file_path"`
		Content  string `json:"content"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	dir := filepath.Dir(in.FilePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(in.FilePath, []byte(in.Content), 0o644); err != nil {
		return "", err
	}
	return "Successfully wrote to " + in.FilePath, nil
}

func runEdit(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		FilePath string `json:"file_path"`
		Edits    []struct {
			OldText string `json:"old_text"`
			NewText string `json:"new_text"`
		} `json:"edits"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if len(in.Edits) == 0 {
		return "", fmt.Errorf("edits must not be empty")
	}

	// 读原文件 + 记录权限
	info, err := os.Stat(in.FilePath)
	if err != nil {
		return "", fmt.Errorf("file not found: %s", in.FilePath)
	}
	b, err := os.ReadFile(in.FilePath)
	if err != nil {
		return "", err
	}
	content := string(b)

	// 逐条校验 + 应用
	for i, e := range in.Edits {
		if e.OldText == "" {
			return "", fmt.Errorf("edit[%d] oldText must not be empty", i)
		}
		n := strings.Count(content, e.OldText)
		if n == 0 {
			return "", fmt.Errorf("edit[%d]: oldText not found in %s", i, in.FilePath)
		}
		if n > 1 {
			return "", fmt.Errorf("edit[%d]: oldText is not unique (%d matches) in %s", i, n, in.FilePath)
		}
		content = strings.Replace(content, e.OldText, e.NewText, 1)
	}

	// 写回，保留原权限
	if err := os.WriteFile(in.FilePath, []byte(content), info.Mode()); err != nil {
		return "", err
	}
	return fmt.Sprintf("Successfully edited %s (%d edits applied)", in.FilePath, len(in.Edits)), nil
}

func runListDir(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if in.Path == "" {
		in.Path = "."
	}

	info, err := os.Stat(in.Path)
	if err != nil {
		return "", fmt.Errorf("path not found: %s", in.Path)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("not a directory: %s", in.Path)
	}

	entries, err := os.ReadDir(in.Path)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "(empty directory)", nil
	}

	// 目录在前，同类型按名字排序
	sort.SliceStable(entries, func(i, j int) bool {
		di, dj := entries[i].IsDir(), entries[j].IsDir()
		if di != dj {
			return di
		}
		return entries[i].Name() < entries[j].Name()
	})

	const maxEntries = 200
	var b strings.Builder
	n := len(entries)
	if n > maxEntries {
		n = maxEntries
	}
	for _, e := range entries[:n] {
		if e.IsDir() {
			fmt.Fprintf(&b, "DIR %s/\n", e.Name())
			continue
		}
		size := ""
		if fi, err := e.Info(); err == nil {
			size = "  (" + humanSize(fi.Size()) + ")"
		}
		fmt.Fprintf(&b, "FILE %s%s\n", e.Name(), size)
	}
	if len(entries) > maxEntries {
		fmt.Fprintf(&b, "(... %d more)\n", len(entries)-maxEntries)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/1024/1024)
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/1024/1024/1024)
	}
}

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

func runBash(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		Command string `json:"command"`
		Timeout int    `json:"timeout"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.Command) == "" {
		return "", fmt.Errorf("command is required")
	}
	if in.Timeout <= 0 {
		in.Timeout = 30
	}

	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(in.Timeout)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "bash", "-c", in.Command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 100 * time.Millisecond

	out, err := cmd.CombinedOutput()
	text := truncate(string(out), 8000)

	if ctx.Err() != nil {
		return text, fmt.Errorf("command canceled")
	}
	if cmdCtx.Err() == context.DeadlineExceeded {
		return text, fmt.Errorf("command timed out after %ds", in.Timeout)
	}
	if err != nil {
		if cmd.ProcessState != nil {
			return fmt.Sprintf("exit %d\n%s", cmd.ProcessState.ExitCode(), text), nil
		}
		return "", fmt.Errorf("bash failed: %w", err)
	}
	if text == "" {
		return "(no output)", nil
	}
	return text, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "\n... (truncated)"
}
