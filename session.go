package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const SessionFileName = ".mini-session.json"

func DefaultSessionPath() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	return filepath.Join(wd, SessionFileName), nil
}

func SaveSession(path string, messages []ChatMessage) error {
	if messages == nil {
		messages = []ChatMessage{}
	}

	data, err := json.MarshalIndent(messages, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), SessionFileName+".*.tmp") // 权限0600
	if err != nil {
		return fmt.Errorf("create temp session file: %w", err)
	}

	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write session: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync session: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close session: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace session file: %w", err)
	}

	return nil
}

func LoadSession(path string) ([]ChatMessage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read session: %w", err)
	}

	var messages []ChatMessage
	if err := json.Unmarshal(data, &messages); err != nil {
		return nil, fmt.Errorf("parse session %s: %w", path, err)
	}

	for i := range messages {
		m := &messages[i]
		if m.Role != "user" && m.Role != "assistant" {
			return nil, fmt.Errorf("parse session %s: message %d has invalid role %q", path, i, m.Role)
		}
		for j := range m.Contents {
			if string(m.Contents[j].Input) == "null" {
				m.Contents[j].Input = nil
			}
		}
	}

	return messages, nil
}
