package main

import (
	"context"
	"fmt"
	"os"
)

// Request 是协议无关的一次模型调用
type Request struct {
	System   []string
	Messages []ChatMessage
	Tools    []Tool
}

// StreamEvent.是两种协议同意后的显示事件
type StreamEvent struct {
	TextDelta string
	ToolStart string
	ToolDelta string
}

// Completion 是这一次调用的最终结果，已经转回内部格式
type Completion struct {
	Text       string
	ToolCalls  []ContentTypeBlock
	StopReason string // "end_turn" 或 "tool_use"
}

type LLM interface {
	Stream(ctx context.Context, req Request, onEvent func(StreamEvent)) (Completion, error)
}

func newLLm(m Model) (LLM, error) {
	key := os.Getenv(m.EnvKey)
	switch m.API {
	case APIAnthropic:
		return newAnthropicLLM(m, key), nil
	case APIOpenAI:
		return newOpenAILLM(m, key), nil
	default:
		return nil, fmt.Errorf("unsupported api %q", m.API)
	}
}
