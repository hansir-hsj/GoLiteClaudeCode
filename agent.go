package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"
)

const (
	MaxRound       = 20
	RequestTimeout = 2 * time.Minute
)

type ChatContentBlockType string

const (
	BlockText       ChatContentBlockType = "text"
	BlockToolUse    ChatContentBlockType = "tool_use"
	BlockToolResult ChatContentBlockType = "tool_result"
)

type ContentTypeBlock struct {
	Type     ChatContentBlockType `json:"type"`
	Text     string               `json:"text,omitempty"`
	ToolID   string               `json:"tool_id,omitempty"`
	ToolName string               `json:"tool_name,omitempty"`
	Input    json.RawMessage      `json:"input,omitempty"`
	Content  string               `json:"content,omitempty"`
	IsError  bool                 `json:"is_error,omitempty"`
}

type ChatMessage struct {
	Role      string             `json:"role,omitempty"`
	Contents  []ContentTypeBlock `json:"contents,omitempty"`
	CreatedAt time.Time          `json:"created_at,omitempty"`
}

type ConfirmFunc func(message string) bool

type Agent struct {
	model               Model
	llm                 LLM
	messages            []ChatMessage
	tools               []Tool
	staticSystemPrompt  string
	dynamicSystemPrompt string
	permissionMode      PermissionMode
	permissionRules     PermissionRules
	confirmed           map[string]struct{}
	confirm             ConfirmFunc
}

func NewAgent(m Model) (*Agent, error) {
	llm, err := newLLm(m)
	if err != nil {
		return nil, err
	}
	return &Agent{
		model:               m,
		llm:                 llm,
		tools:               defaultTools(),
		staticSystemPrompt:  buildStaticSystemPrompt(),
		dynamicSystemPrompt: buildDynamicSystemPrompt(),
		permissionMode:      ModeDefault,
	}, nil
}

func (a *Agent) Model() Model {
	return a.model
}

func (a *Agent) SetModel(m Model) error {
	if os.Getenv(m.EnvKey) == "" {
		return fmt.Errorf("set %s for model %s", m.EnvKey, m.ID)
	}
	llm, err := newLLm(m)
	if err != nil {
		return err
	}
	a.model = m
	a.llm = llm
	return nil
}

func (a *Agent) Chat(ctx context.Context, userText string) error {
	a.messages = append(a.messages, ChatMessage{
		Role:      "user",
		Contents:  []ContentTypeBlock{{Type: BlockText, Text: userText}},
		CreatedAt: time.Now(),
	})

	for round := 1; ; round++ {
		if round > MaxRound {
			return fmt.Errorf("stopped after %d rounds of tool calls", MaxRound)
		}

		var print streamPrinter
		reply, err := a.llm.Stream(ctx, Request{
			System:   []string{a.staticSystemPrompt, a.dynamicSystemPrompt, fmt.Sprintf("Permission mode: %s. Tool permissions are enforced by the application.", a.permissionMode)},
			Messages: a.messages,
			Tools:    a.tools,
		}, print.Event)
		if err != nil {
			print.Finish()
			return err
		}
		print.Finish()
		fmt.Println()

		contents := make([]ContentTypeBlock, 0, 1+len(reply.ToolCalls))
		if reply.Text != "" {
			contents = append(contents, ContentTypeBlock{Type: BlockText, Text: reply.Text})
		}
		contents = append(contents, reply.ToolCalls...)
		a.messages = append(a.messages, ChatMessage{
			Role:      "assistant",
			Contents:  contents,
			CreatedAt: time.Now(),
		})

		if reply.StopReason != "tool_use" {
			return nil
		}
		if len(reply.ToolCalls) == 0 {
			return fmt.Errorf("stop reason is tool_use but no tool call was returned")
		}

		results := make([]ContentTypeBlock, 0, len(reply.ToolCalls))
		for _, call := range reply.ToolCalls {
			out, err := a.runTool(ctx, call.ToolName, call.Input)
			result := ContentTypeBlock{
				Type:    BlockToolResult,
				ToolID:  call.ToolID,
				Content: out,
				IsError: err != nil,
			}
			if err != nil {
				if out != "" {
					result.Content = out + "\nError: " + err.Error()
				} else {
					result.Content = "Error: " + err.Error()
				}
			}
			results = append(results, result)
		}
		a.messages = append(a.messages, ChatMessage{
			Role:      "user",
			Contents:  results,
			CreatedAt: time.Now(),
		})
	}
}

type streamPrinter struct {
	toolOpen bool
}

func (p *streamPrinter) Event(ev StreamEvent) {
	switch {
	case ev.TextDelta != "":
		p.Finish()
		fmt.Print(ev.TextDelta)
	case ev.ToolStart != "":
		p.Finish()
		fmt.Printf("\ntool_use -> %s(", ev.ToolStart)
		p.toolOpen = true
	case ev.ToolDelta != "":
		fmt.Print(ev.ToolDelta)
	}
}

func (p *streamPrinter) Finish() {
	if p.toolOpen {
		fmt.Print(")\n")
		p.toolOpen = false
	}
}

func (a *Agent) runTool(ctx context.Context, name string, input json.RawMessage) (string, error) {
	t, ok := findTool(a.tools, name)
	if !ok {
		return "", fmt.Errorf("unknown tool %s", name)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	decision := checkPermission(name, input, a.permissionMode, a.permissionRules)

	switch decision.Action {
	case PermissionDeny:
		return "", fmt.Errorf("permission denied: %s", decision.Message)
	case PermissionConfirm:
		if _, approved := a.confirmed[decision.Key]; !approved {
			if a.confirm == nil {
				return "", fmt.Errorf("permission denied: confirmation unavailable: %s", decision.Message)
			}

			approved := a.confirm(decision.Message)
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if !approved {
				return "", fmt.Errorf("permission denied by user: %s", decision.Message)
			}

			if a.confirmed == nil {
				a.confirmed = make(map[string]struct{})
			}
			a.confirmed[decision.Key] = struct{}{}
		}
	case PermissionAllow:
	default:
		return "", fmt.Errorf("unknown permission decision %q", decision.Action)
	}

	return t.Run(ctx, input)
}

func (a *Agent) History() []ChatMessage {
	return slices.Clone(a.messages)
}

func (a *Agent) LoadHistory(messages []ChatMessage) {
	a.messages = slices.Clone(messages)
	a.confirmed = nil
}

func (a *Agent) ClearHistory() {
	a.messages = nil
	a.confirmed = nil
}
