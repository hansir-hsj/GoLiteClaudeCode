# GoLiteClaudeCode

A lightweight coding agent for the terminal, written in Go for learning and fun.

一个用 Go 编写的轻量级终端编程 Agent，用来学习，也图个好玩。

## Usage / 使用

```bash
export ZAI_CODING_CN_API_KEY=your-key

go run .                      # REPL / 交互模式
go run . "explain main.go"    # one-shot / 单次执行
go run . --resume             # resume last session / 恢复上次会话
```

REPL commands: `/clear` resets history, `exit` or `quit` leaves.

REPL 命令：`/clear` 清空历史，`exit` 或 `quit` 退出。

## Acknowledgements / 致谢

Inspired by [claude-code-from-scratch](https://github.com/Windy3f3f3f3f/claude-code-from-scratch), implemented in Go.

受 [claude-code-from-scratch](https://github.com/Windy3f3f3f3f/claude-code-from-scratch) 启发，使用 Go 实现。

## License

MIT
