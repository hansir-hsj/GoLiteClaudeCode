package main

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

type cliOptions struct {
	Resume bool
	Prompt string
}

func parseArgs(args []string, stderr io.Writer) (cliOptions, error) {
	var opts cliOptions

	fs := flag.NewFlagSet("GoLiteClaudeCode", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&opts.Resume, "resume", false, "resume the last saved session")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: GoLiteClaudeCode [--resume] [prompt...]")
		fmt.Fprintln(fs.Output(), " Without a prompt, starts an interactive REPL.")
		fmt.Fprintln(fs.Output(), " With a prompt, runs it once and exits.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return cliOptions{}, err
	}

	opts.Prompt = strings.TrimSpace(strings.Join(fs.Args(), " "))
	return opts, nil
}
