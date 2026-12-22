package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/agent"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/cli"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/llm"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/permission"
	"github.com/hansir-hsj/GoLiteClaudeCode/internal/session"
)

func main() {
	opts, err := cli.ParseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	sessionPath, err := session.DefaultSessionPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "session error:", err)
		os.Exit(1)
	}

	model, err := llm.DefaultModel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	a, err := agent.NewAgent(model)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "permissions error:", err)
		os.Exit(1)
	}

	// 用户规则在前，项目规则在后，两者追加合并
	rules, err := permission.LoadPermissionRules(
		filepath.Join(homeDir, ".golite", "settings.json"),
		filepath.Join(".golite", "settings.json"),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "permissions error:", err)
		os.Exit(1)
	}

	a.SetPermissionMode(opts.PermissionMode)
	a.SetPermissionRules(rules)

	fmt.Fprintf(os.Stderr, "(model %s, permissions %s)\n", model.ID, opts.PermissionMode)

	if code := cli.Run(a, opts, sessionPath); code != 0 {
		os.Exit(code)
	}
}
