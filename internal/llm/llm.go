package llm

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/tool"
)

const (
	RequestTimeout = 2 * time.Minute
)

// Usage 是协议无关的 token 使用量。
//
// 字段使用互不重叠的语义：
// InputTokens 只记录未命中缓存的输入 token；
// CacheReadTokens 记录从缓存读取的 token；
// CacheCreationTokens 记录写入缓存的 token；
// OutputTokens 记录输出 token。
type Usage struct {
	InputTokens         int
	OutputTokens        int
	CacheReadTokens     int
	CacheCreationTokens int
}

// Request 是协议无关的一次模型调用
type Request struct {
	System    []string
	Messages  []conversation.ChatMessage
	Tools     []tool.Tool
	MaxTokens int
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
	ToolCalls  []conversation.ContentBlock
	StopReason string // "end_turn" 或 "tool_use"
	Usage      Usage
}

type LLM interface {
	Stream(ctx context.Context, req Request, onEvent func(StreamEvent)) (Completion, error)
}

func NewLLM(m Model) (LLM, error) {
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
