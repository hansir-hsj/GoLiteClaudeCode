# GoLiteClaudeCode

A lightweight coding agent for the terminal, written in Go for learning and fun.

一个用 Go 编写的轻量级终端编程 Agent，用来学习，也图个好玩。

## Usage / 使用

```bash
export ZAI_CODING_CN_API_KEY=your-key
export MODEL=zai-coding-cn/glm-5.4   # optional / 可选

go run .                      # REPL / 交互模式
go run . "explain main.go"    # one-shot / 单次执行
go run . --resume             # resume last session / 恢复上次会话
```

| Command / 命令 | Description / 说明 |
|---|---|
| `/model` | Show the current model / 显示当前模型 |
| `/model <id>` | Switch model and save the session / 切换模型并保存会话 |
| `/clear` | Clear history / 清空历史 |
| `exit`, `quit` | Leave the REPL / 退出 |

Models / 模型：

| ID | Protocol / 协议 |
|---|---|
| `zai-coding-cn/glm-5.3-flash` | OpenAI-compatible / OpenAI 兼容，默认 |
| `zai-coding-cn/glm-5.4` | Anthropic-compatible / Anthropic 兼容 |

`MODEL` selects the initial model. `/model` changes it during a session, and `--resume` restores the saved choice.

`MODEL` 决定启动时使用的模型。会话中用 `/model` 切换，`--resume` 会恢复上次保存的选择。

More models can be added in `.golite-models.json` without changing code. See [models.example.json](models.example.json). Entries with an existing ID replace the built-in model; new IDs are added. Set `MODELS_FILE` to use another path.

更多模型写在 `.golite-models.json` 里，不用改代码。格式见 [models.example.json](models.example.json)。相同 ID 会覆盖内置模型，新 ID 会追加。可以用 `MODELS_FILE` 指定其他路径。

## Acknowledgements / 致谢

Inspired by [claude-code-from-scratch](https://github.com/Windy3f3f3f3f/claude-code-from-scratch), implemented in Go.

受 [claude-code-from-scratch](https://github.com/Windy3f3f3f3f/claude-code-from-scratch) 启发，使用 Go 实现。

## License

MIT
