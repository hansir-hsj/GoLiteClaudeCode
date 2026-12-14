package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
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
	for _, s := range req.System {
		system = append(system, anthropic.TextBlockParam{Text: s})
	}

	stream := l.client.Messages.NewStreaming(reqCtx, anthropic.MessageNewParams{
		Model:     anthropic.Model(l.model.Name),
		MaxTokens: 102400,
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

	out := Completion{StopReason: "end_turn"}
	if full.StopReason == anthropic.StopReasonToolUse {
		out.StopReason = "tool_use"
	}
	var text strings.Builder
	for _, blk := range full.Content {
		switch v := blk.AsAny().(type) {
		case anthropic.TextBlock:
			text.WriteString(v.Text)
		case anthropic.ToolUseBlock:
			out.ToolCalls = append(out.ToolCalls, ContentTypeBlock{
				Type:     BlockToolUse,
				ToolID:   v.ID,
				ToolName: v.Name,
				Input:    v.Input,
			})
		}
	}
	out.Text = text.String()
	return out, nil
}

func toAnthropicMessages(messages []ChatMessage) []anthropic.MessageParam {
	params := make([]anthropic.MessageParam, 0, len(messages))
	for _, m := range messages {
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

func toAnthropicTools(tools []Tool) []anthropic.ToolUnionParam {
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
