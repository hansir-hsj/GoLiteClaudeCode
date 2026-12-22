package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
)

func runWrite(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		FilePath string `json:"file_path"`
		Content  string `json:"content"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	dir := filepath.Dir(in.FilePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(in.FilePath, []byte(in.Content), 0o644); err != nil {
		return "", err
	}
	return "Successfully wrote to " + in.FilePath, nil
}
