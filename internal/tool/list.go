package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

func runListDir(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if in.Path == "" {
		in.Path = "."
	}

	info, err := os.Stat(in.Path)
	if err != nil {
		return "", fmt.Errorf("path not found: %s", in.Path)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("not a directory: %s", in.Path)
	}

	entries, err := os.ReadDir(in.Path)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "(empty directory)", nil
	}

	// 目录在前，同类型按名字排序
	sort.SliceStable(entries, func(i, j int) bool {
		di, dj := entries[i].IsDir(), entries[j].IsDir()
		if di != dj {
			return di
		}
		return entries[i].Name() < entries[j].Name()
	})

	const maxEntries = 200
	var b strings.Builder
	n := len(entries)
	if n > maxEntries {
		n = maxEntries
	}
	for _, e := range entries[:n] {
		if e.IsDir() {
			fmt.Fprintf(&b, "DIR %s/\n", e.Name())
			continue
		}
		size := ""
		if fi, err := e.Info(); err == nil {
			size = "  (" + humanSize(fi.Size()) + ")"
		}
		fmt.Fprintf(&b, "FILE %s%s\n", e.Name(), size)
	}
	if len(entries) > maxEntries {
		fmt.Fprintf(&b, "(... %d more)\n", len(entries)-maxEntries)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/1024/1024)
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/1024/1024/1024)
	}
}
