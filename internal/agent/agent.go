package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/compaction"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/conversation"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/llm"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/permission"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/prompt"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/tool"
)

const (
	MaxRound           = 20
	MaxCompactFailures = 3
)

type ConfirmFunc func(message string) bool

type NoticeFunc func(message string)

type InfoFunc func(message string)

type StreamHandler interface {
	Event(ev llm.StreamEvent)
	Finish()
	EndTurn()
}

type noopStreamHandler struct{}

func (noopStreamHandler) Event(llm.StreamEvent) {}
func (noopStreamHandler) Finish()               {}
func (noopStreamHandler) EndTurn()              {}

type Agent struct {
	model               llm.Model
	client              llm.LLM
	messages            []conversation.ChatMessage
	tools               []tool.Tool
	staticSystemPrompt  string
	dynamicSystemPrompt string
	permissionMode      permission.PermissionMode
	permissionRules     permission.PermissionRules
	confirmed           map[string]struct{}
	confirm             ConfirmFunc
	stream              StreamHandler
	notice              NoticeFunc
	info                InfoFunc
	lastInputTokens     int
	totalInputTokens    int
	totalOutputTokens   int
	totalCacheRead      int
	totalCacheCreation  int
	lastAPICallTime     time.Time
	compactionDir       string
	compactFailures     int
	lastCacheRead       int
	lastCacheCreation   int
}

func NewAgent(m llm.Model) (*Agent, error) {
	client, err := llm.NewLLM(m)
	if err != nil {
		return nil, err
	}
	return &Agent{
		model:               m,
		client:              client,
		tools:               tool.DefaultTools(),
		staticSystemPrompt:  prompt.BuildStaticSystemPrompt(),
		dynamicSystemPrompt: prompt.BuildDynamicSystemPrompt(),
		permissionMode:      permission.ModeDefault,
		confirmed:           make(map[string]struct{}),
	}, nil
}

func (a *Agent) SetPermissionMode(mode permission.PermissionMode) {
	a.permissionMode = mode
}

func (a *Agent) SetPermissionRules(rules permission.PermissionRules) {
	a.permissionRules = rules
}

func (a *Agent) SetConfirm(fn ConfirmFunc) {
	a.confirm = fn
}

func (a *Agent) SetStreamHandler(handler StreamHandler) {
	a.stream = handler
}

func (a *Agent) SetNoticeHandler(fn NoticeFunc) {
	a.notice = fn
}

func (a *Agent) SetInfoHandler(fn InfoFunc) {
	a.info = fn
}

func (a *Agent) warn(message string) {
	if a.notice != nil {
		a.notice(message)
	}
}

func (a *Agent) notifyInfo(message string) {
	if a.info != nil {
		a.info(message)
	}
}

func (a *Agent) SetCompactionDir(dir string) {
	a.compactionDir = dir
}

func (a *Agent) Model() llm.Model {
	return a.model
}

func (a *Agent) SetModel(m llm.Model) error {
	if os.Getenv(m.EnvKey) == "" {
		return fmt.Errorf("set %s for model %s", m.EnvKey, m.ID)
	}
	client, err := llm.NewLLM(m)
	if err != nil {
		return err
	}
	a.model = m
	a.client = client
	a.lastInputTokens = 0
	a.lastAPICallTime = time.Time{}
	a.lastCacheRead = 0
	a.lastCacheCreation = 0
	return nil
}

func (a *Agent) Chat(ctx context.Context, userText string) error {
	a.messages = append(a.messages, conversation.NewUserMessage(userText))

	if err := a.compactAtTurnBoundary(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		a.warn("auto-compact failed: " + err.Error())
	}

	for round := 1; ; round++ {
		if round > MaxRound {
			a.messages = append(a.messages, conversation.NewAssistantMessage(
				conversation.ContentBlock{
					Type: conversation.BlockText,
					Text: fmt.Sprintf("Stopped after %d rounds of tool calls.", MaxRound),
				},
			))
			return fmt.Errorf("stopped after %d rounds of tool calls", MaxRound)
		}

		var print StreamHandler = a.stream
		if print == nil {
			print = noopStreamHandler{}
		}

		a.messages = compaction.RunPreRequestPipeline(
			a.messages,
			compaction.Utilization(a.lastInputTokens, a.model),
			a.cacheHot(),
			time.Now(),
			a.lastAPICallTime,
		)

		reply, err := a.client.Stream(ctx, llm.Request{
			System:   []string{a.staticSystemPrompt, a.dynamicSystemPrompt, fmt.Sprintf("Permission mode: %s. Tool permissions are enforced by the application.", a.permissionMode)},
			Messages: a.messages,
			Tools:    a.tools,
		}, print.Event)
		if err != nil {
			print.Finish()
			return err
		}
		print.Finish()
		print.EndTurn()
		a.recordUsage(reply.Usage)

		contents := make([]conversation.ContentBlock, 0, 1+len(reply.ToolCalls))
		if reply.Text != "" {
			contents = append(contents, conversation.ContentBlock{Type: conversation.BlockText, Text: reply.Text})
		}
		contents = append(contents, reply.ToolCalls...)
		a.messages = append(a.messages, conversation.NewAssistantMessage(contents...))

		if reply.StopReason != "tool_use" {
			return nil
		}
		if len(reply.ToolCalls) == 0 {
			return fmt.Errorf("stop reason is tool_use but no tool call was returned")
		}

		results := make([]conversation.ContentBlock, 0, len(reply.ToolCalls))
		for _, call := range reply.ToolCalls {
			out, err := a.runTool(ctx, call.ToolName, call.Input)
			out, persistedPath, persistErr := compaction.PrepareToolResult(
				call.ToolName,
				out,
				compaction.Options{Dir: a.compactionDir},
			)
			if persistErr != nil {
				a.warn("failed to persist large tool result: " + persistErr.Error())
			}
			if persistedPath != "" {
				a.notifyInfo("large tool result saved to " + persistedPath)
			}
			result := conversation.ContentBlock{
				Type:    conversation.BlockToolResult,
				ToolID:  call.ToolID,
				Content: out,
				IsError: err != nil,
			}
			if err != nil {
				if out != "" {
					result.Content = out + "\nError: " + err.Error()
				} else {
					result.Content = "Error: " + err.Error()
				}
			}
			results = append(results, result)
		}
		a.messages = append(a.messages, conversation.NewToolResultMessage(results...))
	}
}

func (a *Agent) recordUsage(usage llm.Usage) {
	a.totalInputTokens += usage.InputTokens
	a.totalOutputTokens += usage.OutputTokens
	a.totalCacheRead += usage.CacheReadTokens
	a.totalCacheCreation += usage.CacheCreationTokens

	a.lastCacheRead = usage.CacheReadTokens
	a.lastCacheCreation = usage.CacheCreationTokens

	inputTokens := compaction.InputTokens(usage)
	if inputTokens == 0 {
		// 某些 OpenAI-compatible 网关不返回 usage，使用字符估算兜底。
		inputTokens = compaction.EstimateTokens(a.messages)
	}
	a.lastInputTokens = inputTokens
	a.lastAPICallTime = time.Now()
}

func (a *Agent) cacheHot() bool {
	if a.lastAPICallTime.IsZero() ||
		time.Since(a.lastAPICallTime) >= compaction.MicrocompactIdle {
		return false
	}

	// 最近请求读取过缓存，或刚刚创建过缓存，才认为缓存仍可能有效。
	return a.lastCacheRead > 0 || a.lastCacheCreation > 0
}

func (a *Agent) summarize(
	ctx context.Context,
	transcript string,
) (string, error) {
	print := noopStreamHandler{}
	reply, err := a.client.Stream(ctx, llm.Request{
		System: []string{compaction.SummarySystemPrompt},
		Messages: []conversation.ChatMessage{
			conversation.NewUserMessage(transcript),
		},
		MaxTokens: 2048,
	}, print.Event)
	if err != nil {
		return "", err
	}
	return reply.Text, nil
}

func (a *Agent) compactAtTurnBoundary(ctx context.Context) error {
	if a.compactFailures >= MaxCompactFailures {
		return nil
	}

	compacted, changed, err := compaction.AutoCompact(
		ctx,
		a.messages,
		a.model,
		a.lastInputTokens,
		a.summarize,
	)
	if err != nil {
		a.compactFailures++
		if a.compactFailures >= MaxCompactFailures {
			return fmt.Errorf(
				"%w (auto-compact disabled after %d consecutive failures)",
				err,
				MaxCompactFailures,
			)
		}
		return err
	}
	a.compactFailures = 0
	if changed {
		a.messages = compacted
		a.lastInputTokens = 0
		a.lastCacheRead = 0
		a.lastCacheCreation = 0
	}
	return nil
}

func (a *Agent) Compact(ctx context.Context) (bool, error) {
	compacted, changed, err := compaction.CompactAll(
		ctx,
		a.messages,
		a.summarize,
	)
	if err != nil {
		return false, err
	}
	if !changed {
		return false, nil
	}
	a.messages = compacted
	a.lastInputTokens = 0
	a.lastCacheRead = 0
	a.lastCacheCreation = 0
	a.compactFailures = 0
	return true, nil
}

func (a *Agent) runTool(ctx context.Context, name string, input json.RawMessage) (string, error) {
	t, ok := tool.FindTool(a.tools, name)
	if !ok {
		return "", fmt.Errorf("unknown tool %s", name)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	decision := permission.CheckPermission(name, input, a.permissionMode, a.permissionRules)

	switch decision.Action {
	case permission.PermissionDeny:
		return "", fmt.Errorf("permission denied: %s", decision.Message)
	case permission.PermissionConfirm:
		if _, approved := a.confirmed[decision.Key]; !approved {
			if a.confirm == nil {
				return "", fmt.Errorf("permission denied: confirmation unavailable: %s", decision.Message)
			}

			approved := a.confirm(decision.Message)
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if !approved {
				return "", fmt.Errorf("permission denied by user: %s", decision.Message)
			}

			if a.confirmed == nil {
				a.confirmed = make(map[string]struct{})
			}
			a.confirmed[decision.Key] = struct{}{}
		}
	case permission.PermissionAllow:
	default:
		return "", fmt.Errorf("unknown permission decision %q", decision.Action)
	}

	return t.Run(ctx, input)
}

func (a *Agent) History() []conversation.ChatMessage {
	return slices.Clone(a.messages)
}

func (a *Agent) LoadHistory(messages []conversation.ChatMessage) {
	a.messages = slices.Clone(messages)
	a.confirmed = make(map[string]struct{})
	a.lastInputTokens = compaction.EstimateTokens(a.messages)
	a.lastAPICallTime = time.Time{}
	a.lastCacheRead = 0
	a.lastCacheCreation = 0
	a.compactFailures = 0
}

func (a *Agent) ClearHistory() {
	a.messages = nil
	a.confirmed = make(map[string]struct{})
	a.lastInputTokens = 0
	a.lastAPICallTime = time.Time{}
	a.lastCacheRead = 0
	a.lastCacheCreation = 0
	a.compactFailures = 0
}
