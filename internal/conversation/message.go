package conversation

import (
	"encoding/json"
	"time"
)

type ChatContentBlockType string

const (
	BlockText       ChatContentBlockType = "text"
	BlockToolUse    ChatContentBlockType = "tool_use"
	BlockToolResult ChatContentBlockType = "tool_result"
)

type ContentBlock struct {
	Type     ChatContentBlockType `json:"type"`
	Text     string               `json:"text,omitempty"`
	ToolID   string               `json:"tool_id,omitempty"`
	ToolName string               `json:"tool_name,omitempty"`
	Input    json.RawMessage      `json:"input,omitempty"`
	Content  string               `json:"content,omitempty"`
	IsError  bool                 `json:"is_error,omitempty"`
}

type ChatMessage struct {
	Role      string         `json:"role,omitempty"`
	Contents  []ContentBlock `json:"contents,omitempty"`
	CreatedAt time.Time      `json:"created_at,omitempty"`
}

func NewUserMessage(text string) ChatMessage {
	return ChatMessage{
		Role: "user",
		Contents: []ContentBlock{{
			Type: BlockText,
			Text: text,
		}},
		CreatedAt: time.Now(),
	}
}

func NewAssistantMessage(contents ...ContentBlock) ChatMessage {
	return ChatMessage{
		Role:      "assistant",
		Contents:  contents,
		CreatedAt: time.Now(),
	}
}

func NewToolResultMessage(results ...ContentBlock) ChatMessage {
	return ChatMessage{
		Role:      "user",
		Contents:  results,
		CreatedAt: time.Now(),
	}
}
