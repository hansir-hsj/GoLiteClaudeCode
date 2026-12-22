package tool

import (
	"context"
	"encoding/json"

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
func DefaultTools() []Tool {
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

// ValidName reports whether name is one of the built-in tool names.
func ValidName(name string) bool {
	switch name {
	case "read_file", "write_file", "edit_file", "list_dir", "grep", "find", "bash":
		return true
	default:
		return false
	}
}

// findTool 按名字查工具
func FindTool(tools []Tool, name string) (Tool, bool) {
	for _, t := range tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}
