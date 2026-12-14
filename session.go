package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const SessionFileName = ".mini-session.json"

type Session struct {
	Model    string        `json:"model,omitempty"`
	Messages []ChatMessage `json:"messages"`
}

func DefaultSessionPath() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	return filepath.Join(wd, SessionFileName), nil
}

func SaveSession(path, modelID string, messages []ChatMessage) error {
	if messages == nil {
		messages = []ChatMessage{}
	}
	return writeSession(path, Session{Model: modelID, Messages: messages})
}

func LoadSession(path string) (Session, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Session{}, fmt.Errorf("read session: %w", err)
	}

	var session Session
	if err := json.Unmarshal(data, &session); err == nil && session.Messages != nil {
		return session, validateMessages(path, session.Messages)
	}

	var old []ChatMessage
	if err := json.Unmarshal(data, &old); err != nil {
		return Session{}, fmt.Errorf("parse session %s: %w", path, err)
	}
	return Session{Messages: old}, validateMessages(path, old)
}

func writeSession(path string, session Session) error {
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), SessionFileName+".*.tmp") // 0600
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

func validateMessages(path string, messages []ChatMessage) error {
	for i := range messages {
		m := &messages[i]
		if m.Role != "user" && m.Role != "assistant" {
			return fmt.Errorf("parse session %s: message %d has invalid role %q", path, i, m.Role)
		}
		for j := range m.Contents {
			if string(m.Contents[j].Input) == "null" {
				m.Contents[j].Input = nil
			}
		}
	}
	return nil
}
