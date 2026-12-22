package cli

import (
	"fmt"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/llm"
)

type streamPrinter struct {
	toolOpen bool
}

func (p *streamPrinter) Event(ev llm.StreamEvent) {
	switch {
	case ev.TextDelta != "":
		p.Finish()
		fmt.Print(ev.TextDelta)
	case ev.ToolStart != "":
		p.Finish()
		fmt.Printf("\ntool_use -> %s(", ev.ToolStart)
		p.toolOpen = true
	case ev.ToolDelta != "":
		fmt.Print(ev.ToolDelta)
	}
}

func (p *streamPrinter) Finish() {
	if p.toolOpen {
		fmt.Print(")\n")
		p.toolOpen = false
	}
}

func (p *streamPrinter) EndTurn() {
	fmt.Println()
}
