package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/peterh/liner"
)

const WelcomeMessage = `
GoLiteClaudeCode v0.4.0
A lightweight coding agent for your terminal.
Type your request, or "exit" to quit.
`

func main() {
	apiKey := os.Getenv("ZAI_CODING_CN_API_KEY")
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "Please set ZAI_CODING_CN_API_KEY first.")
		os.Exit(1)
	}

	agent := NewAgent()

	fmt.Printf(WelcomeMessage + "\n")

	line := liner.NewLiner()
	defer line.Close()
	line.SetCtrlCAborts(true)

	for {
		input, err := line.Prompt("> ")
		if err != nil {
			switch {
			case errors.Is(err, liner.ErrPromptAborted):
				fmt.Println()
				continue
			case errors.Is(err, io.EOF):
				fmt.Println()
				return
			default:
				fmt.Fprintln(os.Stderr, "prompt error:", err)
				return
			}
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}
		if input == "exit" {
			return
		}

		if err := runTurn(agent, input); err != nil {
			if errors.Is(err, context.Canceled) {
				fmt.Fprintln(os.Stderr, "chat canceled")
				continue
			}
			fmt.Fprintln(os.Stderr, "chat error:", err)
		}
	}
}

func runTurn(a *Agent, input string) error {
	// 每一轮对话使用独立的可取消 Context。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	return a.Chat(ctx, input)
}
