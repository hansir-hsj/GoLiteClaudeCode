package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func runEdit(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		FilePath string `json:"file_path"`
		Edits    []struct {
			OldText string `json:"old_text"`
			NewText string `json:"new_text"`
		} `json:"edits"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if len(in.Edits) == 0 {
		return "", fmt.Errorf("edits must not be empty")
	}

	// 读原文件 + 记录权限
	info, err := os.Stat(in.FilePath)
	if err != nil {
		return "", fmt.Errorf("file not found: %s", in.FilePath)
	}
	b, err := os.ReadFile(in.FilePath)
	if err != nil {
		return "", err
	}
	content := string(b)

	// 逐条校验 + 应用
	for i, e := range in.Edits {
		if e.OldText == "" {
			return "", fmt.Errorf("edit[%d] oldText must not be empty", i)
		}
		n := strings.Count(content, e.OldText)
		if n == 0 {
			return "", fmt.Errorf("edit[%d]: oldText not found in %s", i, in.FilePath)
		}
		if n > 1 {
			return "", fmt.Errorf("edit[%d]: oldText is not unique (%d matches) in %s", i, n, in.FilePath)
		}
		content = strings.Replace(content, e.OldText, e.NewText, 1)
	}

	// 写回，保留原权限
	if err := os.WriteFile(in.FilePath, []byte(content), info.Mode()); err != nil {
		return "", err
	}
	return fmt.Sprintf("Successfully edited %s (%d edits applied)", in.FilePath, len(in.Edits)), nil
}
