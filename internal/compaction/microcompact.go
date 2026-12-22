package compaction

import (
	"time"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
)

const (
	MicrocompactIdle = 5 * time.Minute
	MicrocompactKeep = 3
	MicrocompactText = "[Old result cleared]"
)

func MicrocompactMessages(messages []conversation.ChatMessage, now time.Time, lastAPICallTime time.Time) []conversation.ChatMessage {
	out := cloneMessages(messages)
	if lastAPICallTime.IsZero() ||
		now.Sub(lastAPICallTime) < MicrocompactIdle {
		return out
	}

	protected := protectRecentResults(out, MicrocompactKeep)
	for i, message := range out {
		for j := range message.Contents {
			block := &out[i].Contents[j]
			if block.Type != conversation.BlockToolResult || block.IsError {
				continue
			}
			if _, keep := protected[[2]int{i, j}]; keep {
				continue
			}
			block.Content = MicrocompactText
		}
	}
	return out
}
