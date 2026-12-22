package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/tool"
)

type openAILLM struct {
	model  Model
	apiKey string
	http   *http.Client
}

type openAIStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type openAIRequest struct {
	Model         string               `json:"model,omitempty"`
	Messages      []openAIMessage      `json:"messages,omitempty"`
	Tools         []openAITool         `json:"tools,omitempty"`
	Stream        bool                 `json:"stream"`
	MaxTokens     int                  `json:"max_tokens,omitempty"`
	StreamOptions *openAIStreamOptions `json:"stream_options,omitempty"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type openAIToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type openAITool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

type openAIUsage struct {
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	PromptTokensDetails struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

type openAIChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content,omitempty"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Usage *openAIUsage `json:"usage,omitempty"`
}

func newOpenAILLM(m Model, apiKey string) *openAILLM {
	return &openAILLM{
		model:  m,
		apiKey: apiKey,
		http:   http.DefaultClient,
	}
}

func (l *openAILLM) Stream(ctx context.Context, req Request, onEvent func(StreamEvent)) (Completion, error) {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = l.model.MaxOutputTokens
	}
	body, err := json.Marshal(openAIRequest{
		Model:         l.model.Name,
		Messages:      toOpenAIMessages(req.System, req.Messages),
		Tools:         toOpenAITools(req.Tools),
		Stream:        true,
		MaxTokens:     maxTokens,
		StreamOptions: &openAIStreamOptions{IncludeUsage: true},
	})
	if err != nil {
		return Completion{}, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(l.model.BaseURL, "/")+"/chat/completions", bytes.NewBuffer(body))
	if err != nil {
		return Completion{}, err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+l.apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := l.http.Do(httpReq)
	if err != nil {
		return Completion{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return Completion{}, fmt.Errorf("openai api status %d: %s", resp.StatusCode, bytes.TrimSpace(b))
	}

	type acc struct {
		id, name string
		args     strings.Builder
	}
	calls := map[int]*acc{}
	var text strings.Builder
	finish := ""
	var usage Usage

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk openAIChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return Completion{}, fmt.Errorf("parse stream chunk: %w", err)
		}
		if chunk.Usage != nil {
			usage = normalizeOpenAIUsage(
				chunk.Usage.PromptTokens,
				chunk.Usage.PromptTokensDetails.CachedTokens,
				chunk.Usage.CompletionTokens,
			)
		}

		if len(chunk.Choices) == 0 {
			continue
		}
		ch := chunk.Choices[0]
		if ch.FinishReason != "" {
			finish = ch.FinishReason
		}
		if ch.Delta.Content != "" {
			text.WriteString(ch.Delta.Content)
			onEvent(StreamEvent{
				TextDelta: ch.Delta.Content,
			})
		}
		for _, tc := range ch.Delta.ToolCalls {
			a := calls[tc.Index]
			if a == nil {
				a = &acc{}
				calls[tc.Index] = a
			}
			if tc.ID != "" {
				a.id = tc.ID
			}
			if tc.Function.Name != "" && a.name == "" {
				a.name = tc.Function.Name
				onEvent(StreamEvent{
					ToolStart: a.name,
				})
			}
			if tc.Function.Arguments != "" {
				a.args.WriteString(tc.Function.Arguments)
				onEvent(StreamEvent{
					ToolDelta: tc.Function.Arguments,
				})
			}
		}
	}
	if err := sc.Err(); err != nil {
		return Completion{}, err
	}

	out := Completion{
		Text:       text.String(),
		StopReason: "end_turn",
		Usage:      usage,
	}
	for i := 0; i < len(calls); i++ {
		a := calls[i]
		if a == nil {
			return Completion{}, fmt.Errorf("missing tool call index %d", i)
		}
		raw := []byte(a.args.String())
		if !json.Valid(raw) {
			return Completion{}, fmt.Errorf("tool %s returned invalid arguments", a.name)
		}
		out.ToolCalls = append(out.ToolCalls, conversation.ContentBlock{
			Type:     conversation.BlockToolUse,
			ToolID:   a.id,
			ToolName: a.name,
			Input:    raw,
		})
	}
	if finish == "tool_calls" || len(out.ToolCalls) > 0 {
		out.StopReason = "tool_use"
	}
	return out, nil
}

func normalizeOpenAIUsage(promptTokens, cachedTokens, completionTokens int) Usage {
	if cachedTokens < 0 {
		cachedTokens = 0
	}
	if cachedTokens > promptTokens {
		cachedTokens = promptTokens
	}

	return Usage{
		InputTokens:     promptTokens - cachedTokens,
		OutputTokens:    completionTokens,
		CacheReadTokens: cachedTokens,
	}
}

func toOpenAIMessages(system []string, messages []conversation.ChatMessage) []openAIMessage {
	out := []openAIMessage{{
		Role:    "system",
		Content: strings.Join(system, "\n\n"),
	}}
	for _, m := range messages {
		switch m.Role {
		case "assistant":
			msg := openAIMessage{Role: "assistant"}
			for _, c := range m.Contents {
				switch c.Type {
				case conversation.BlockText:
					msg.Content += c.Text
				case conversation.BlockToolUse:
					var call openAIToolCall
					call.ID = c.ToolID
					call.Type = "function"
					call.Function.Name = c.ToolName
					call.Function.Arguments = string(c.Input)
					msg.ToolCalls = append(msg.ToolCalls, call)
				}
			}
			out = append(out, msg)
		case "user":
			var text strings.Builder
			for _, c := range m.Contents {
				switch c.Type {
				case conversation.BlockText:
					text.WriteString(c.Text)
				case conversation.BlockToolResult:
					out = append(out, openAIMessage{
						Role:       "tool",
						ToolCallID: c.ToolID,
						Content:    c.Content,
					})
				}
			}
			if text.Len() > 0 {
				out = append(out, openAIMessage{
					Role:    "user",
					Content: text.String(),
				})
			}
		}
	}

	return out
}

func toOpenAITools(tools []tool.Tool) []openAITool {
	out := make([]openAITool, 0, len(tools))
	for _, t := range tools {
		params, _ := json.Marshal(t.Schema)
		tool := openAITool{
			Type: "function",
		}
		tool.Function.Name = t.Name
		tool.Function.Description = t.Description
		tool.Function.Parameters = params
		out = append(out, tool)
	}
	return out
}
