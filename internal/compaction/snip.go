package compaction

import (
	"encoding/json"
	"path/filepath"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
)

const (
	SnipThresholdPercent = 60
	SnipCacheGatePercent = 75
	SnipKeepRecent       = 3
	SnipPlaceholder      = "[Content snipped - re-read if needed]"
)

type toolUseInfo struct {
	name     string
	filePath string
}

func SnipMessages(messages []conversation.ChatMessage, utilization float64, cacheHot bool) []conversation.ChatMessage {
	out := cloneMessages(messages)

	if utilization <= SnipThresholdPercent/100.0 {
		return out
	}
	if cacheHot && utilization < SnipCacheGatePercent/100.0 {
		return out
	}

	uses := map[string]toolUseInfo{}
	for _, message := range out {
		for _, block := range message.Contents {
			if block.Type != conversation.BlockToolUse {
				continue
			}
			info := toolUseInfo{name: block.ToolName}
			if block.ToolName == "read_file" {
				var input struct {
					FilePath string `json:"file_path"`
				}
				_ = json.Unmarshal(block.Input, &input)
				if input.FilePath != "" {
					info.filePath = filepath.Clean(input.FilePath)
				}
			}
			uses[block.ToolID] = info
		}
	}

	protected := protectRecentResults(out, SnipKeepRecent)
	latestRead := map[string][2]int{}
	searchGroups := map[string][][2]int{}

	// 统计时需要包含 protected 结果，否则 protected 会变成额外的“保留名额”。
	for i, message := range out {
		for j, block := range message.Contents {
			if block.Type != conversation.BlockToolResult || block.IsError {
				continue
			}
			pos := [2]int{i, j}
			info := uses[block.ToolID]
			switch info.name {
			case "read_file":
				if info.filePath != "" {
					latestRead[info.filePath] = pos
				}
			case "grep", "find", "list_dir", "bash":
				searchGroups[info.name] = append(
					searchGroups[info.name],
					pos,
				)
			}
		}
	}

	keepSearch := map[[2]int]struct{}{}
	for _, positions := range searchGroups {
		start := len(positions) - SnipKeepRecent
		if start < 0 {
			start = 0
		}
		for _, pos := range positions[start:] {
			keepSearch[pos] = struct{}{}
		}
	}

	// 只修改未 protected 的结果，保留 tool_use 和最近 3 个工具结果。
	for i, message := range out {
		for j := range message.Contents {
			block := &out[i].Contents[j]
			if block.Type != conversation.BlockToolResult || block.IsError {
				continue
			}
			pos := [2]int{i, j}
			if _, keep := protected[pos]; keep {
				continue
			}
			info := uses[block.ToolID]
			switch info.name {
			case "read_file":
				if info.filePath != "" && latestRead[info.filePath] != pos {
					block.Content = SnipPlaceholder
				}
			case "grep", "find", "list_dir", "bash":
				if _, keep := keepSearch[pos]; !keep {
					block.Content = SnipPlaceholder
				}
			}
		}
	}
	return out
}
