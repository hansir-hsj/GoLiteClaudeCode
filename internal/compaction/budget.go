package compaction

import (
	"fmt"
	"unicode/utf8"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
)

const (
	BudgetStartPercent = 50
	BudgetHighPercent  = 70
	BudgetLowChars     = 30000
	BudgetHighChars    = 15000
)

func BudgetMessages(messages []conversation.ChatMessage, utilization float64) []conversation.ChatMessage {
	out := cloneMessages(messages)
	if utilization < BudgetStartPercent/100.0 {
		return out
	}

	budget := BudgetLowChars
	if utilization > BudgetHighPercent/100.0 {
		budget = BudgetHighChars
	}

	for i := range out {
		for j := range out[i].Contents {
			block := &out[i].Contents[j]
			if block.Type != conversation.BlockToolResult || block.IsError {
				continue
			}
			if utf8.RuneCountInString(block.Content) <= budget {
				continue
			}

			runes := []rune(block.Content)
			keepEach := (budget - 80) / 2
			if keepEach < 0 {
				keepEach = 0
			}
			cut := len(runes) - keepEach*2
			block.Content = string(runes[:keepEach]) +
				fmt.Sprintf(
					"\n\n[... budgeted: %d chars truncated ...]\n\n",
					cut,
				) +
				string(runes[len(runes)-keepEach:])
		}
	}
	return out
}
