package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func runRead(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		FilePath string `json:"file_path"`
		Offset   int    `json:"offset"`
		Limit    int    `json:"limit"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if in.Offset <= 0 {
		in.Offset = 1
	}
	if in.Limit <= 0 {
		in.Limit = 2000
	}

	b, err := os.ReadFile(in.FilePath)
	if err != nil {
		return "", err
	}

	lines := strings.Split(string(b), "\n")
	total := len(lines)

	start := in.Offset - 1
	if start >= total {
		return "", fmt.Errorf("offset %d is past end of file (%d lines)", in.Offset, total)
	}
	end := min(start+in.Limit, total)

	var bld strings.Builder
	for i := start; i < end; i++ {
		fmt.Fprintf(&bld, "%4d | %s\n", i+1, lines[i])
	}
	if end < total {
		fmt.Fprintf(&bld, "... (%d more lines, continue with offset %d)", total-end, end+1)
	}

	return strings.TrimRight(bld.String(), "\n"), nil
}
