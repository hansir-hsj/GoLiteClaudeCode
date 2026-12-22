package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/permission"
)

type Options struct {
	Resume         bool
	Prompt         string
	PermissionMode permission.PermissionMode
}

func ParseArgs(args []string, stderr io.Writer) (Options, error) {
	opts := Options{PermissionMode: permission.ModeDefault}
	var plan, acceptEdits, yolo, dontAsk bool

	fs := flag.NewFlagSet("GoLiteClaudeCode", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&opts.Resume, "resume", false, "resume the last saved session")
	fs.BoolVar(&plan, "plan", false, "allow read-only tools")
	fs.BoolVar(&acceptEdits, "accept-edits", false, "automatically allow file edits")
	fs.BoolVar(&yolo, "yolo", false, "skip confirmation, still enforce deny rules")
	fs.BoolVar(&dontAsk, "dont-ask", false, "deny actions that require confirmation")

	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: GoLiteClaudeCode [options] [prompt...]")
		fmt.Fprintln(fs.Output(), " Without a prompt, starts an interactive REPL.")
		fmt.Fprintln(fs.Output(), " With a prompt, runs it once and exits.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return Options{}, err
	}

	selected := 0
	options := []struct {
		enabled bool
		mode    permission.PermissionMode
	}{
		{plan, permission.ModePlan},
		{acceptEdits, permission.ModeAcceptEdits},
		{yolo, permission.ModeBypassPermissions},
		{dontAsk, permission.ModeDontAsk},
	}

	for _, option := range options {
		if option.enabled {
			selected++
			opts.PermissionMode = option.mode
		}
	}

	if selected > 1 {
		err := fmt.Errorf("choose only one permission mode")
		fmt.Fprintln(stderr, err)
		return Options{}, err
	}

	// 命令行剩余参数拼接成一句完整的提示词，并去除首尾空格
	opts.Prompt = strings.TrimSpace(strings.Join(fs.Args(), " "))
	return opts, nil
}
