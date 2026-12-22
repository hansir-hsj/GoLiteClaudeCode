package compaction

import (
	"unicode/utf8"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/llm"
)

const (
	ReserveTokens   = 20000
	CompactPercent  = 85
	EstimateDivisor = 4
)

// 返回扣除溢出预留后的有效上下文窗口
func EffectiveWindow(model llm.Model) int {
	window := model.ContextWindow
	if window <= 0 {
		window = llm.DefaultContextWindow
	}
	effective := window - ReserveTokens
	if effective <= 0 {
		effective = window / 2
	}
	if effective <= 0 {
		effective = window
	}
	return effective
}

func Utilization(lastInputTokens int, model llm.Model) float64 {
	window := EffectiveWindow(model)
	if window <= 0 {
		return 0
	}
	return float64(lastInputTokens) / float64(window)
}

func ShouldAutoCompact(lastInputTokens int, model llm.Model) bool {
	if lastInputTokens <= 0 {
		return false
	}
	return Utilization(lastInputTokens, model) >= float64(CompactPercent)/100
}

func InputTokens(usage llm.Usage) int {
	return usage.InputTokens + usage.CacheReadTokens + usage.CacheCreationTokens + usage.OutputTokens
}

// 在网关没有返回 usage 时做出略估算
func EstimateTokens(messages []conversation.ChatMessage) int {
	total := 0
	for _, message := range messages {
		for _, block := range message.Contents {
			total += utf8.RuneCountInString(block.Text)
			total += utf8.RuneCountInString(block.Content)
			total += utf8.RuneCountInString(block.ToolName)
			total += len(block.Input)
		}
	}
	return (total + EstimateDivisor - 1) / EstimateDivisor
}
