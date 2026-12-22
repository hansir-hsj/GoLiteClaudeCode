package permission

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hansir-hsj/GoLiteClaudeCode/internal/tool"
)

type PermissionRule struct {
	Tool    string
	Pattern string // 空字符串表示匹配该工具所有调用
}

type PermissionRules struct {
	Allow []PermissionRule
	Deny  []PermissionRule
}

func parsePermissionRule(text string) (PermissionRule, error) {
	text = strings.TrimSpace(text)
	rule := PermissionRule{
		Tool: text,
	}

	if tool, rest, found := strings.Cut(text, "("); found {
		if !strings.HasSuffix(rest, ")") || len(rest) == 1 {
			return PermissionRule{}, fmt.Errorf("invalid permission rule %q", text)
		}
		rule.Tool = tool
		rule.Pattern = strings.TrimSuffix(rest, ")")
	}

	if !tool.ValidName(rule.Tool) {
		return PermissionRule{}, fmt.Errorf("unknown tool in rule %q", text)
	}

	if strings.Contains(strings.TrimSuffix(rule.Pattern, "*"), "*") {
		return PermissionRule{}, fmt.Errorf("only a trailing * is supported in rule %q", text)
	}

	if rule.Tool != "bash" && rule.Pattern != "" {
		absolute, err := filepath.Abs(rule.Pattern)
		if err != nil {
			return PermissionRule{}, fmt.Errorf("resolve rule %q: %w", text, err)
		}
		rule.Pattern = absolute
	}

	return rule, nil
}

func (r PermissionRule) matches(toolName, target string) bool {
	if r.Tool != toolName {
		return false
	}
	if r.Pattern == "" {
		return true
	}
	if prefix, found := strings.CutSuffix(r.Pattern, "*"); found {
		return strings.HasPrefix(target, prefix)
	}
	return target == r.Pattern
}

func LoadPermissionRules(paths ...string) (PermissionRules, error) {
	var rules PermissionRules

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return PermissionRules{}, fmt.Errorf("read permissions %s: %w", path, err)
		}

		var settings struct {
			Permissions struct {
				Allow []string `json:"allow"`
				Deny  []string `json:"deny"`
			} `json:"permissions"`
		}
		if err := json.Unmarshal(data, &settings); err != nil {
			return PermissionRules{}, fmt.Errorf("parse permissions %s: %w", path, err)
		}

		rules.Allow, err = appendPermissionRules(rules.Allow, settings.Permissions.Allow)
		if err != nil {
			return PermissionRules{}, fmt.Errorf("permissions %s: %w", path, err)
		}

		rules.Deny, err = appendPermissionRules(rules.Deny, settings.Permissions.Deny)
		if err != nil {
			return PermissionRules{}, fmt.Errorf("permissions %s: %w", path, err)
		}
	}

	return rules, nil
}

func appendPermissionRules(rules []PermissionRule, texts []string) ([]PermissionRule, error) {
	for _, text := range texts {
		rule, err := parsePermissionRule(text)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, nil
}
