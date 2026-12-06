package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// Tool 是一个可被模型调用的工具：
// - Name/Description/Schema 是给模型看的“说明书”
// - Run 是真正干活的函数，入参是模型生成的原始 JSON
type Tool struct {
	Name        string
	Description string
	Schema      anthropic.ToolInputSchemaParam
	Run         func(input json.RawMessage) (string, error)
}

// 内置工具
func defaultTools() []Tool {
	return []Tool{
		{
			Name:        "read_file",
			Description: "Read the contents of a file. Returns the file content with line numbers.",
			Schema: anthropic.ToolInputSchemaParam{
				Properties: map[string]any{
					"file_path": map[string]any{
						"type":        "string",
						"description": "The path to the file to read",
					},
				},
				Required: []string{"file_path"},
			},
			Run: func(input json.RawMessage) (string, error) {
				var in struct {
					FilePath string `json:"file_path"`
				}
				if err := json.Unmarshal(input, &in); err != nil {
					return "", err
				}
				b, err := os.ReadFile(in.FilePath)
				if err != nil {
					return "", err
				}
				lines := strings.Split(string(b), "\n")
				for i, l := range lines {
					lines[i] = fmt.Sprintf("%4d | %s", i+1, l)
				}
				return strings.Join(lines, "\n"), nil
			},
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
			Run: func(input json.RawMessage) (string, error) {
				var in struct {
					FilePath string `json:"file_path"`
					Content  string `json:"content"`
				}
				if err := json.Unmarshal(input, &in); err != nil {
					return "", err
				}
				if err := os.WriteFile(in.FilePath, []byte(in.Content), 0o644); err != nil {
					return "", err
				}
				return "Successfully wrote to " + in.FilePath, nil
			},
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
