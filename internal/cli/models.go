package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/llm"
)

func modelList() string {
	models, err := llm.Models()
	if err != nil {
		return err.Error()
	}

	var b strings.Builder
	for _, m := range models {
		mark := " "
		if os.Getenv(m.EnvKey) != "" {
			mark = "*"
		}
		fmt.Fprintf(&b, "  %s %-32s %s\n", mark, m.ID, m.API)
	}
	return strings.TrimRight(b.String(), "\n")
}
