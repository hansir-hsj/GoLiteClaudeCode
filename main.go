package main

import (
	"context"
	"errors"
	"flag"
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
Type your request, "/clear" to reset history, or "exit" to quit.
`

func main() {
	opts, err := parseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	apiKey := os.Getenv("ZAI_CODING_CN_API_KEY")
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "Please set ZAI_CODING_CN_API_KEY first.")
		os.Exit(1)
	}

	sessionPath, err := DefaultSessionPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "session error:", err)
		os.Exit(1)
	}

	agent := NewAgent()

	if opts.Resume {
		resumeSession(agent, sessionPath)
	}

	if opts.Prompt != "" {
		os.Exit(runOneShot(agent, opts.Prompt, sessionPath))
	}

	runREPL(agent, sessionPath)
}

func resumeSession(a *Agent, path string) {
	messages, err := LoadSession(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		fmt.Fprintln(os.Stderr, "(no saved session, starting fresh)")
	case err != nil:
		fmt.Fprintln(os.Stderr, "warning: cannot resume session:", err)
	default:
		a.LoadHistory(messages)
		fmt.Fprintf(os.Stderr, "(resumed %d messages)\n", len(messages))
	}
}

func autoSave(a *Agent, path string) {
	if err := SaveSession(path, a.History()); err != nil {
		fmt.Fprintln(os.Stderr, "warning: cannot save session:", err)
	}
}

func runOneShot(a *Agent, prompt, sessionPath string) int {
	if err := runTurn(a, prompt); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "chat canceled")
			return 130
		}
		fmt.Fprintln(os.Stderr, "chat error:", err)
		return 1
	}
	autoSave(a, sessionPath)
	return 0
}

func runREPL(a *Agent, sessionPath string) {
	fmt.Print(WelcomeMessage + "\n")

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
		switch input {
		case "":
			continue
		case "exit", "quit":
			return
		case "/clear":
			a.ClearHistory()
			autoSave(a, sessionPath)
			fmt.Println("(history cleared)")
			continue
		}

		if err := runTurn(a, input); err != nil {
			if errors.Is(err, context.Canceled) {
				fmt.Fprintln(os.Stderr, "chat canceled")
				continue
			}
			fmt.Fprintln(os.Stderr, "chat error:", err)
			continue
		}

		autoSave(a, sessionPath)
	}
}

func runTurn(a *Agent, input string) error {
	// 每一轮对话使用独立的可取消 Context。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	return a.Chat(ctx, input)
}
