package cli

import (
	"fmt"
	"strings"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/agent"
	"github.com/peterh/liner"
)

func configureConfirmation(a *agent.Agent, line *liner.State) {
	a.SetConfirm(nil)

	// 确认 stdin 是终端，非交互环境不弹确认，需要确认的操作会被拒绝
	if _, err := liner.TerminalMode(); err != nil {
		return
	}

	a.SetConfirm(func(message string) bool {
		fmt.Printf("\nPermission required\n%s\n", message)
		answer, err := line.Prompt("Allow for this session? [y/N] ")
		if err != nil {
			return false
		}

		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
			return true
		case "n", "no":
			return false
		}

		return false
	})
}
