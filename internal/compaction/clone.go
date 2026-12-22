package compaction

import (
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
)

func cloneMessages(messages []conversation.ChatMessage) []conversation.ChatMessage {
	out := make([]conversation.ChatMessage, len(messages))
	for i, message := range messages {
		out[i] = message
		out[i].Contents = append([]conversation.ContentBlock(nil), message.Contents...)
	}
	return out
}

func resultPositions(messages []conversation.ChatMessage) [][2]int {
	var positions [][2]int
	for i, message := range messages {
		for j, block := range message.Contents {
			if block.Type == conversation.BlockToolResult {
				positions = append(positions, [2]int{i, j})
			}
		}
	}
	return positions
}

func protectRecentResults(messages []conversation.ChatMessage, keep int) map[[2]int]struct{} {
	positions := resultPositions(messages)
	protected := make(map[[2]int]struct{})
	start := len(positions) - keep
	if start < 0 {
		start = 0
	}
	for _, position := range positions[start:] {
		protected[position] = struct{}{}
	}
	return protected
}
