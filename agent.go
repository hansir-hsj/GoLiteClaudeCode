package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	MaxRound = 20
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

type Agent struct {
	client              anthropic.Client
	messages            []ChatMessage
	tools               []Tool
	staticSystemPrompt  string
	dynamicSystemPrompt string
}

func NewAgent() *Agent {
	apiKey := os.Getenv("ZAI_CODING_CN_API_KEY")
	agent := &Agent{
		client: anthropic.NewClient(
			option.WithAPIKey(apiKey),
			option.WithBaseURL("https://open.bigmodel.cn/api/anthropic"),
		),
		tools:               defaultTools(),
		staticSystemPrompt:  buildStaticSystemPrompt(),
		dynamicSystemPrompt: buildDynamicSystemPrompt(),
	}
	return agent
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

		// 每次请求单独超时，避免单次卡死拖垮整轮
		reqCtx, cancel := context.WithTimeout(ctx, time.Minute)

		stream := a.client.Messages.NewStreaming(reqCtx,
			anthropic.MessageNewParams{
				Model:     "glm-5.3-flash",
				MaxTokens: 102400,
				System: []anthropic.TextBlockParam{
					{Text: a.staticSystemPrompt},
					{Text: a.dynamicSystemPrompt},
				},
				Messages: a.toAnthropicMessageParams(),
				Tools:    toolDefinitions(a.tools),
			})

		var fullMessage anthropic.Message
		for stream.Next() {
			ev := stream.Current()
			if err := fullMessage.Accumulate(ev); err != nil {
				cancel()
				stream.Close()
				return fmt.Errorf("accumulate error: %v\n", err)
			}

			switch e := ev.AsAny().(type) {
			case anthropic.ContentBlockDeltaEvent:
				switch delta := e.Delta.AsAny().(type) {
				case anthropic.TextDelta:
					fmt.Print(delta.Text)
				}
			}
		}

		streamErr := stream.Err()
		stream.Close()
		cancel()

		if err := streamErr; err != nil {
			return fmt.Errorf("stream error: %v\n", err)
		}
		fmt.Println()

		// 把模型这一回合计入历史
		a.messages = append(a.messages, a.fromAnthropicMessage(fullMessage))

		// 模型不再要求工具，则本轮结束
		if fullMessage.StopReason != anthropic.StopReasonToolUse {
			return nil
		}

		// 执行所有 tool_use，把结果作为一条 user 消息喂回去
		var results []ContentTypeBlock
		for _, blk := range fullMessage.Content {
			tu, ok := blk.AsAny().(anthropic.ToolUseBlock)
			if !ok {
				continue
			}
			fmt.Printf("tool_use -> %s(%s)\n", tu.Name, string(tu.Input))
			out, err := a.runTool(ctx, tu.Name, tu.Input)
			results = append(results, ContentTypeBlock{
				Type:    BlockToolResult,
				ToolID:  tu.ID,
				Content: out,
				IsError: err != nil,
			})
			if err != nil {
				if out != "" {
					results[len(results)-1].Content = out + "\nError: " + err.Error()
				} else {
					results[len(results)-1].Content = "Error: " + err.Error()
				}
			}
		}

		if len(results) == 0 {
			return fmt.Errorf("stop_reason=tool_use but no tool_use block parsed")
		}

		a.messages = append(a.messages, ChatMessage{
			Role:      "user",
			Contents:  results,
			CreatedAt: time.Now(),
		})
	}

}

func (a *Agent) runTool(ctx context.Context, name string, input json.RawMessage) (string, error) {
	t, ok := findTool(a.tools, name)
	if !ok {
		return "", fmt.Errorf("unknown tool %s", name)
	}
	return t.Run(ctx, input)
}

func (a *Agent) toAnthropicMessageParams() []anthropic.MessageParam {
	params := make([]anthropic.MessageParam, 0, len(a.messages))
	for _, m := range a.messages {
		var blocks []anthropic.ContentBlockParamUnion
		for _, c := range m.Contents {
			switch c.Type {
			case BlockText:
				blocks = append(blocks, anthropic.NewTextBlock(c.Text))
			case BlockToolUse:
				blocks = append(blocks, anthropic.NewToolUseBlock(c.ToolID, c.Input, c.ToolName))
			case BlockToolResult:
				blocks = append(blocks, anthropic.NewToolResultBlock(c.ToolID, c.Content, c.IsError))
			}
		}

		switch m.Role {
		case "user":
			params = append(params, anthropic.NewUserMessage(blocks...))
		case "assistant":
			params = append(params, anthropic.NewAssistantMessage(blocks...))
		}
	}
	return params
}

func (a *Agent) fromAnthropicMessage(msg anthropic.Message) ChatMessage {
	out := ChatMessage{
		Role:      string(msg.Role),
		CreatedAt: time.Now(),
	}

	for _, blk := range msg.Content {
		switch v := blk.AsAny().(type) {
		case anthropic.TextBlock:
			out.Contents = append(out.Contents, ContentTypeBlock{
				Type: BlockText,
				Text: v.Text,
			})
		case anthropic.ToolUseBlock:
			out.Contents = append(out.Contents, ContentTypeBlock{
				Type:     BlockToolUse,
				ToolID:   v.ID,
				ToolName: v.Name,
				Input:    v.Input,
			})
		}

	}

	return out
}

func (a *Agent) History() []ChatMessage {
	return slices.Clone(a.messages)
}

func (a *Agent) LoadHistory(messages []ChatMessage) {
	a.messages = slices.Clone(messages)
}

func (a *Agent) ClearHistory() {
	a.messages = nil
}
