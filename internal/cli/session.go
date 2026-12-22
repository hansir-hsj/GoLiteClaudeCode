package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/agent"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/llm"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/session"
)

func resumeSession(a *agent.Agent, path string) {
	saved, err := session.LoadSession(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		fmt.Fprintln(os.Stderr, "(no saved session, starting fresh)")
		return
	case err != nil:
		fmt.Fprintln(os.Stderr, "warning: cannot resume session:", err)
		return
	}

	a.LoadHistory(saved.Messages)
	if saved.Model != "" {
		if m, ok := llm.LookupModel(saved.Model); ok {
			if err := a.SetModel(m); err != nil {
				fmt.Fprintln(os.Stderr, "warning:", err)
			}
		} else {
			fmt.Fprintf(os.Stderr, "warning: saved model %q is unavailable\n", saved.Model)
		}
	}

	fmt.Fprintf(os.Stderr, "(resumed %d messages, model %s)\n", len(saved.Messages), a.Model().ID)
}

func autoSave(a *agent.Agent, path string) {
	if err := session.SaveSession(path, a.Model().ID, a.History()); err != nil {
		fmt.Fprintln(os.Stderr, "warning: cannot save session:", err)
	}
}
