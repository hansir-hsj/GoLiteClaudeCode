package llm

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/tool"
)

type anthropicLLM struct {
	client anthropic.Client
	model  Model
}

func newAnthropicLLM(m Model, apiKey string) *anthropicLLM {
	return &anthropicLLM{
		model: m,
		client: anthropic.NewClient(
			option.WithAPIKey(apiKey),
			option.WithBaseURL(m.BaseURL),
		),
	}
}

func (l *anthropicLLM) Stream(ctx context.Context, req Request, onEvent func(StreamEvent)) (Completion, error) {
	reqCtx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()

	system := make([]anthropic.TextBlockParam, 0, len(req.System))
	for i, s := range req.System {
		block := anthropic.TextBlockParam{Text: s}
		// 第一个 system block 是稳定的静态提示词，适合作为缓存断点。
		if i == 0 {
			block.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
		system = append(system, block)
	}

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = l.model.MaxOutputTokens
	}
	if maxTokens <= 0 {
		maxTokens = DefaultMaxOutputTokens
	}

	stream := l.client.Messages.NewStreaming(reqCtx, anthropic.MessageNewParams{
		Model:     anthropic.Model(l.model.Name),
		MaxTokens: int64(maxTokens),
		System:    system,
		Messages:  toAnthropicMessages(req.Messages),
		Tools:     toAnthropicTools(req.Tools),
	})
	defer stream.Close()

	var full anthropic.Message
	for stream.Next() {
		ev := stream.Current()
		if err := full.Accumulate(ev); err != nil {
			return Completion{}, fmt.Errorf("accumulate response: %w", err)
		}
		switch e := ev.AsAny().(type) {
		case anthropic.ContentBlockStartEvent:
			if tool, ok := e.ContentBlock.AsAny().(anthropic.ToolUseBlock); ok {
				onEvent(StreamEvent{ToolStart: tool.Name})
			}
		case anthropic.ContentBlockDeltaEvent:
			switch d := e.Delta.AsAny().(type) {
			case anthropic.TextDelta:
				onEvent(StreamEvent{TextDelta: d.Text})
			case anthropic.InputJSONDelta:
				onEvent(StreamEvent{ToolDelta: d.PartialJSON})
			}
		}
	}
	if err := stream.Err(); err != nil {
		return Completion{}, fmt.Errorf("stream: %w", err)
	}

	out := Completion{
		StopReason: "end_turn",
		Usage: Usage{
			InputTokens:         int(full.Usage.InputTokens),
			OutputTokens:        int(full.Usage.OutputTokens),
			CacheReadTokens:     int(full.Usage.CacheReadInputTokens),
			CacheCreationTokens: int(full.Usage.CacheCreationInputTokens),
		},
	}
	if full.StopReason == anthropic.StopReasonToolUse {
		out.StopReason = "tool_use"
	}

	var text strings.Builder
	for _, blk := range full.Content {
		switch v := blk.AsAny().(type) {
		case anthropic.TextBlock:
			text.WriteString(v.Text)
		case anthropic.ToolUseBlock:
			out.ToolCalls = append(out.ToolCalls, conversation.ContentBlock{
				Type:     conversation.BlockToolUse,
				ToolID:   v.ID,
				ToolName: v.Name,
				Input:    v.Input,
			})
		}
	}
	out.Text = text.String()
	return out, nil
}

func toAnthropicMessages(messages []conversation.ChatMessage) []anthropic.MessageParam {
	params := make([]anthropic.MessageParam, 0, len(messages))
	for _, m := range messages {
		var blocks []anthropic.ContentBlockParamUnion
		for _, c := range m.Contents {
			switch c.Type {
			case conversation.BlockText:
				blocks = append(blocks, anthropic.NewTextBlock(c.Text))
			case conversation.BlockToolUse:
				blocks = append(blocks, anthropic.NewToolUseBlock(c.ToolID, c.Input, c.ToolName))
			case conversation.BlockToolResult:
				blocks = append(blocks, anthropic.NewToolResultBlock(c.ToolID, c.Content, c.IsError))
			}
		}
		switch m.Role {
		case "user":
			params = append(params, anthropic.NewUserMessage(blocks...))
		case "assistant":
			params = append(params, anthropic.NewAssistantMessage(blocks...))
		}

		// 滚动缓存断点：只标记本次请求副本的最后一条消息
		if len(params) > 0 {
			last := &params[len(params)-1]
			if last.OfUser != nil && len(last.OfAssistant.Content) > 0 {
				lastBlock := &last.OfUser.Content[len(last.OfUser.Content)-1]
				if lastBlock.OfText != nil {
					lastBlock.OfText.CacheControl = anthropic.NewCacheControlEphemeralParam()
				} else if lastBlock.OfToolUse != nil {
					lastBlock.OfToolResult.CacheControl = anthropic.NewCacheControlEphemeralParam()
				}
			} else if last.OfAssistant != nil && len(last.OfAssistant.Content) > 0 {
				lastBlock := &last.OfAssistant.Content[len(last.OfAssistant.Content)-1]
				if lastBlock.OfText != nil {
					lastBlock.OfText.CacheControl = anthropic.NewCacheControlEphemeralParam()
				} else if lastBlock.OfToolUse != nil {
					lastBlock.OfToolUse.CacheControl = anthropic.NewCacheControlEphemeralParam()
				}
			}
		}
	}
	return params
}

func toAnthropicTools(tools []tool.Tool) []anthropic.ToolUnionParam {
	defs := make([]anthropic.ToolUnionParam, 0, len(tools))
	for _, t := range tools {
		tp := anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: t.Schema,
		}
		defs = append(defs, anthropic.ToolUnionParam{OfTool: &tp})
	}
	return defs
}
