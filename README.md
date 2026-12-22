# GoLiteClaudeCode

A lightweight coding agent for the terminal, written in Go for learning and fun.

一个用 Go 编写的轻量级终端编程 Agent，用于学习，也图个好玩。

## Quick Start / 快速开始

```bash
# Required API key for the built-in models / 内置模型需要设置 API Key
export ZAI_CODING_CN_API_KEY=your-key
export MODEL=zai-coding-cn/glm-5.4        # optional / 可选

go run .                                  # REPL / 交互模式
go run . "explain main.go"                # one-shot / 单次执行
go run . --resume                         # resume session / 恢复上次会话
go run . --plan                           # read-only mode / 只读模式
```

Session history is stored in `.mini-session.json` in the working directory.

会话历史保存在当前工作目录的 `.mini-session.json` 中。

## CLI Options / 命令行参数

Flags must be placed before the prompt / 参数需要写在 prompt 之前：

| Flag | Description / 说明 |
|---|---|
| `--resume` | Resume the last session / 恢复上次会话 |
| `--plan` | Read-only mode / 只读模式 |
| `--accept-edits` | Allow file edits automatically / 自动允许文件编辑 |
| `--dont-ask` | Deny actions requiring confirmation / 自动拒绝需要确认的操作 |
| `--yolo` | Skip confirmation, still enforce deny rules / 跳过确认，但仍执行 deny 规则 |
| `--help` | Show help / 显示帮助 |

Permission mode flags are mutually exclusive; omitted means `default`.
权限模式参数互斥，不传时使用默认的 `default` 模式。

## REPL Commands / 交互命令

| Command | Description / 说明 |
|---|---|
| `/model` | Show current model and available models / 显示当前模型和模型列表 |
| `/model <id>` | Switch model and save session / 切换模型并保存会话 |
| `/clear` | Clear history and temporary approvals / 清空历史和临时授权 |
| `/compact` | Compact conversation history / 压缩对话历史 |
| `exit`, `quit` | Leave the REPL / 退出 |

## Models & Configuration / 模型与配置

Built-in models / 内置模型：

| ID | Protocol / 协议 |
|---|---|
| `zai-coding-cn/glm-5.3-flash` | OpenAI-compatible / OpenAI 兼容，默认 |
| `zai-coding-cn/glm-5.4` | Anthropic-compatible / Anthropic 兼容 |

`MODEL` selects the initial model; `/model` switches it in-session and `--resume` restores the saved choice.

`MODEL` 决定启动时使用的模型；会话中用 `/model` 切换，`--resume` 会恢复上次保存的选择。

Add or override models in `.golite-models.json` without changing code. See [models.example.json](models.example.json); use `MODELS_FILE` to load another path.

可以在 `.golite-models.json` 中增加或覆盖模型，无需改代码。格式见 [models.example.json](models.example.json)；可用 `MODELS_FILE` 指定其他路径。

| Field / 字段 | Required / 必填 | Default / 默认值 | Meaning / 含义 |
|---|---|---|---|
| `id` | yes | — | Model ID used by `MODEL` / `MODEL` 使用的 ID |
| `name` | yes | — | API model name / 发送给 API 的模型名 |
| `api` | yes | — | `openai-completions` or `anthropic-messages` |
| `base_url` | yes | — | Provider API base URL / 接口地址 |
| `env_key` | yes | — | API key environment variable / API Key 环境变量 |
| `context_window` | no | `128000` | Context window / 上下文窗口 |
| `max_output_tokens` | no | `8192` | Max output per request / 单次最大输出；必须小于 `context_window` |

## Permissions / 权限与安全

| Mode | Flag | Behavior / 行为 |
|---|---|---|
| `default` | — | 危险 Shell、新建或覆盖文件时询问 / Ask for risky shell and file create/overwrite |
| `plan` | `--plan` | 只读，禁止修改文件和执行 Shell / Read-only, block writes and shell |
| `acceptEdits` | `--accept-edits` | 允许文件编辑，危险 Shell 仍询问 / Allow edits, ask for risky shell |
| `dontAsk` | `--dont-ask` | 自动拒绝文件编辑和危险 Shell / Deny edits and risky shell |
| `bypassPermissions` | `--yolo` | 跳过确认，但显式 `deny` 规则仍生效 / Skip confirmation; deny rules still apply |

Permission rules are merged from `~/.golite/settings.json` and `.golite/settings.json`. See [settings.example.json](settings.example.json). Project settings are executable policy—only use them in trusted projects.

权限规则合并自 `~/.golite/settings.json` 和 `.golite/settings.json`，格式见 [settings.example.json](settings.example.json)。项目配置会直接生效，请只在可信项目中使用。

- Rules support `tool`, `tool(exact value)`, and `tool(prefix*)`.
- `deny` rules win over `allow` rules and all modes; `plan` cannot be bypassed by `allow`.
- Approved actions are remembered only for the current session; `/clear` resets them.
- Dangerous command detection is a safety guard, not an OS sandbox.

- 规则支持工具全匹配、精确值和尾部 `*` 前缀匹配。
- `deny` 规则优先于 `allow` 和所有模式；`allow` 无法绕过 `plan`。
- 用户确认只在当前会话内记忆，`/clear` 会清空授权。
- 危险命令检测是安全护栏，不等同于操作系统级沙箱。

## Context Management / 上下文管理

Before each model request the agent tracks token usage and runs Budget/Snip/Microcompact cleanup on old tool results. At user-turn boundaries, when usage reaches 85% of the effective window (`context_window - 20000`), it summarizes older history.

Agent 会统计 Token 使用量，并在每次模型请求前运行 Budget/Snip/Microcompact 清理旧工具结果。在用户轮次边界，使用率达到有效窗口（`context_window - 20000`）的 85% 时，会自动摘要旧历史。

### Large Tool Results / 大工具结果

- Results over 30KB are saved to `~/.golite/tool-results/{timestamp}-{tool-name}.txt`.
- Directories use `0700`; files use `0600`.
- Context keeps a 200-line preview and the file path; `read_file` can retrieve the full result.
- Results still over 50K characters are truncated head-and-tail as a fallback.
- Saved files are not automatically removed. A notice is printed on success; persistence failures emit a warning and fall back to truncation.

- 超过 30KB 的工具结果保存到 `~/.golite/tool-results/{timestamp}-{tool-name}.txt`。
- 目录权限为 `0700`，文件权限为 `0600`。
- 上下文中保留 200 行预览和文件路径，可用 `read_file` 查看完整内容。
- 超过 50K 字符的结果会做头尾截断兜底。
- 保存文件不会自动清理。保存成功会输出提示，失败会输出 warning 并退回截断。

## Project Structure / 项目结构

| Path | Responsibility / 职责 |
|---|---|
| `main.go` | Entry point and dependency wiring / 入口与依赖组装 |
| `internal/cli` | Flags, REPL, confirmation, terminal output / 命令行与终端交互 |
| `internal/agent` | Agent loop, tool dispatch, permission coordination / Agent 循环与工具编排 |
| `internal/llm` | LLM interface, model catalog, Anthropic/OpenAI adapters / 模型协议适配 |
| `internal/conversation` | Shared message/content types / 共享对话类型 |
| `internal/tool` | Tool definitions and implementations / 工具定义与实现 |
| `internal/permission` | Modes, rules, dangerous command checks / 权限模式与规则 |
| `internal/compaction` | Context trimming, persistence, summaries / 上下文压缩与持久化 |
| `internal/prompt` | Static and dynamic system prompts / 系统提示词 |
| `internal/session` | Session persistence / 会话持久化 |

## Development / 开发

```bash
go test ./...
go vet ./...
gofmt -l .
```

## Acknowledgements / 致谢

Inspired by [claude-code-from-scratch](https://github.com/Windy3f3f3f3f/claude-code-from-scratch), implemented in Go.

受 [claude-code-from-scratch](https://github.com/Windy3f3f3f3f/claude-code-from-scratch) 启发，使用 Go 实现。

## License

MIT
