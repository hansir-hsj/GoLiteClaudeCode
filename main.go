package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	apiKey := os.Getenv("ZAI_CODING_CN_API_KEY")
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "Please set ZAI_CODING_CN_API_KEY first.")
		os.Exit(1)
	}

	// Ctrl+C 时 ctx 被取消，正在进行的流会立刻中断
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	agent := NewAgent()
	if err := agent.Chat(ctx, "用 bash 工具执行 pwd，不要用其它工具"); err != nil {
		fmt.Fprintln(os.Stderr, "chat error:", err)
		os.Exit(1)
	}
}
