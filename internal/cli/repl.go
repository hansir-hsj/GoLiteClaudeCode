package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/agent"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/llm"
	"github.com/peterh/liner"
)

const WelcomeMessage = `
GoLiteClaudeCode v0.6.0
A lightweight coding agent for your terminal.
Type your request, "/clear" to reset history, "/compact" to compact history, or "/model" to change model, or "exit" to quit.
`

// Run starts the requested CLI workflow: resume, one-shot, or interactive REPL.
func Run(a *agent.Agent, opts Options, sessionPath string) int {
	a.SetStreamHandler(&streamPrinter{})
	a.SetNoticeHandler(func(message string) {
		fmt.Fprintln(os.Stderr, "warning:", message)
	})
	a.SetInfoHandler(func(message string) {
		fmt.Fprintln(os.Stderr, message)
	})

	if opts.Resume {
		resumeSession(a, sessionPath)
	}

	if opts.Prompt != "" {
		return runOneShot(a, opts.Prompt, sessionPath)
	}

	runREPL(a, sessionPath)
	return 0
}

func runOneShot(a *agent.Agent, prompt, sessionPath string) int {
	line := liner.NewLiner()
	defer line.Close()
	line.SetCtrlCAborts(true)
	configureConfirmation(a, line)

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

func runREPL(a *agent.Agent, sessionPath string) {
	fmt.Print(WelcomeMessage + "\n")

	line := liner.NewLiner()
	defer line.Close()
	line.SetCtrlCAborts(true)
	configureConfirmation(a, line)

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
		case "/compact":
			if handleCompactCommand(a) {
				autoSave(a, sessionPath)
			}
			continue
		}

		if input == "/model" {
			handleModelCommand(a, "")
			continue
		}
		if name, ok := strings.CutPrefix(input, "/model "); ok {
			if handleModelCommand(a, strings.TrimSpace(name)) {
				autoSave(a, sessionPath)
			}
			continue
		}

		if strings.HasPrefix(input, "model ") {
			fmt.Println("model commands start with /model")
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

func runTurn(a *agent.Agent, input string) error {
	// 每一轮对话使用独立的可取消 Context。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	return a.Chat(ctx, input)
}

func handleModelCommand(a *agent.Agent, name string) bool {
	if name == "" {
		fmt.Printf("current: %s\n%s\n", a.Model().ID, modelList())
		return false
	}

	m, found := llm.LookupModel(name)
	if !found {
		fmt.Printf("unknown model %q\n%s\n", name, modelList())
		return false
	}

	if err := a.SetModel(m); err != nil {
		fmt.Println(err)
		return false
	}

	fmt.Printf("(model %s)\n", m.ID)
	return true
}

func handleCompactCommand(a *agent.Agent) bool {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	compacted, err := a.Compact(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "compact error:", err)
		return false
	}
	if !compacted {
		fmt.Println("(nothing to compact)")
		return false
	}
	fmt.Println("(conversation compacted)")
	return true
}
