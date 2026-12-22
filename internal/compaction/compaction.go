package compaction

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/llm"
)

type SummarizeFunc func(ctx context.Context, transcript string) (string, error)

const SummarySystemPrompt = "You are a conversation summarizer. Be concise but preserve important details."

// Transcript 把历史渲染成纯文本，避免摘要请求携带工具配对结构。
func Transcript(messages []conversation.ChatMessage) string {
	var b strings.Builder
	for _, message := range messages {
		fmt.Fprintf(&b, "%s: ", message.Role)
		for _, block := range message.Contents {
			switch block.Type {
			case conversation.BlockText:
				b.WriteString(block.Text)
			case conversation.BlockToolUse:
				fmt.Fprintf(
					&b,
					"[tool call %s %s]",
					block.ToolName,
					string(block.Input),
				)
			case conversation.BlockToolResult:
				fmt.Fprintf(&b, "[tool result %s]", block.Content)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func RunPreRequestPipeline(messages []conversation.ChatMessage, utilization float64, cacheHot bool, now time.Time, lastAPICallTime time.Time) []conversation.ChatMessage {
	out := BudgetMessages(messages, utilization)
	out = SnipMessages(out, utilization, cacheHot)
	out = MicrocompactMessages(out, now, lastAPICallTime)
	return out
}

func AutoCompact(ctx context.Context, messages []conversation.ChatMessage, model llm.Model, lastInputTokens int, summarize SummarizeFunc) ([]conversation.ChatMessage, bool, error) {
	if !ShouldAutoCompact(lastInputTokens, model) || len(messages) < 3 {
		return cloneMessages(messages), false, nil
	}

	last := messages[len(messages)-1]
	if last.Role != "user" {
		return cloneMessages(messages), false, nil
	}

	older := messages[:len(messages)-1]
	summary, err := summarize(ctx, Transcript(older))
	if err != nil {
		return cloneMessages(messages), false, fmt.Errorf("summarize conversation: %w", err)
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return cloneMessages(messages), false, fmt.Errorf("summarize conversation: empty summary")
	}

	out := []conversation.ChatMessage{
		conversation.NewUserMessage(
			"[Previous conversation summary]\n" + summary,
		),
		conversation.NewAssistantMessage(conversation.ContentBlock{
			Type: conversation.BlockText,
			Text: "Understood. I have the context from our previous conversation.",
		}),
		last,
	}
	return out, true, nil
}

func CompactAll(ctx context.Context, messages []conversation.ChatMessage, summarize SummarizeFunc) ([]conversation.ChatMessage, bool, error) {
	if len(messages) < 2 {
		return cloneMessages(messages), false, nil
	}

	summary, err := summarize(ctx, Transcript(messages))
	if err != nil {
		return cloneMessages(messages), false, fmt.Errorf("summarize conversation: %w", err)
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return cloneMessages(messages), false, fmt.Errorf("summarize conversation: empty summary")
	}

	return []conversation.ChatMessage{
		conversation.NewUserMessage(
			"[Previous conversation summary]\n" + summary,
		),
		conversation.NewAssistantMessage(conversation.ContentBlock{
			Type: conversation.BlockText,
			Text: "Understood. I have the context from our previous conversation.",
		}),
	}, true, nil
}
