package compaction

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	PersistThresholdBytes  = 30 * 1024
	TruncateThresholdRunes = 50000
	PreviewLines           = 200
)

type Options struct {
	Dir string
}

// PersistLargeResult 保存完整结果，并返回带路径的预览。
func PersistLargeResult(
	toolName string,
	result string,
	opts Options,
) (string, string, error) {
	if len(result) <= PersistThresholdBytes {
		return result, "", nil
	}

	dir := opts.Dir
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", err
		}
		dir = filepath.Join(home, ".golite", "tool-results")
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}

	safeName := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_' {
			return r
		}
		return '-'
	}, toolName)

	path := filepath.Join(
		dir,
		fmt.Sprintf("%d-%s.txt", time.Now().UnixNano(), safeName),
	)
	if err := os.WriteFile(path, []byte(result), 0o600); err != nil {
		return "", "", err
	}

	lines := strings.Split(result, "\n")
	preview := lines
	if len(preview) > PreviewLines {
		preview = preview[:PreviewLines]
	}
	sizeKB := float64(len(result)) / 1024

	return fmt.Sprintf(
		"[Result too large (%.1f KB, %d lines). Full output saved to %s. You can use read_file to see the full result.]\n\nPreview (first %d lines):\n%s",
		sizeKB,
		len(lines),
		path,
		PreviewLines,
		strings.Join(preview, "\n"),
	), path, nil
}

// TruncateResult 保留头尾，用于极端超长结果兜底。
func TruncateResult(result string) string {
	if utf8.RuneCountInString(result) <= TruncateThresholdRunes {
		return result
	}

	runes := []rune(result)
	keepEach := (TruncateThresholdRunes - 60) / 2
	cut := len(runes) - keepEach*2
	if cut < 0 {
		cut = 0
	}

	return string(runes[:keepEach]) +
		fmt.Sprintf("\n\n[... truncated %d chars ...]\n\n", cut) +
		string(runes[len(runes)-keepEach:])
}

// PrepareToolResult 先持久化，再做兜底截断。
// 返回内容、持久化文件路径（未持久化时为空）和错误。
func PrepareToolResult(
	toolName string,
	result string,
	opts Options,
) (string, string, error) {
	if len(result) > PersistThresholdBytes {
		preview, path, err := PersistLargeResult(toolName, result, opts)
		if err != nil {
			return TruncateResult(result), "", fmt.Errorf(
				"persist large tool result: %w",
				err,
			)
		}
		return TruncateResult(preview), path, nil
	}
	return TruncateResult(result), "", nil
}
