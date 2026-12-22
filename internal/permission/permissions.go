package permission

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// PermissionAction 表示权限检查结果
type PermissionAction string

const (
	PermissionAllow   PermissionAction = "allow"
	PermissionDeny    PermissionAction = "deny"
	PermissionConfirm PermissionAction = "confirm"
)

type PermissionMode string

// PermissionMode 权限交互模式，控制 Agent 操作放行、询问、拒绝策略
const (
	// ModeDefault 默认模式
	// 普通操作：直接放行
	// 需要确认的操作：暂停并询问用户
	// 适用：日常使用
	ModeDefault PermissionMode = "default"

	// ModePlan 计划模式
	// 普通操作：仅允许读取
	// 需要确认的操作：写入、Shell 操作直接拒绝
	// 适用：先调查、分析、制定计划，防止 Agent 提前执行命令
	ModePlan PermissionMode = "plan"

	// ModeAcceptEdits 允许编辑模式
	// 普通操作：读取、编辑放行
	// 需要确认的操作：危险 Shell 操作仍询问用户
	// 适用：信任 Agent 修改项目文件，但不希望它直接执行高风险命令
	ModeAcceptEdits PermissionMode = "acceptEdits"

	// ModeBypassPermissions 绕过权限校验模式
	// 普通操作：放行
	// 需要确认的操作：直接放行，不再询问
	// 适用：用户明确指定的全自动执行环境
	ModeBypassPermissions PermissionMode = "bypassPermissions"

	// ModeDontAsk 无交互自动化模式
	// 读取工具和普通 Shell 命令：放行
	// 危险 Shell 命令：自动拒绝
	// 文件编辑工具：直接拒绝
	// 适用：CI 等无人值守、无法响应确认提示的自动化场景
	ModeDontAsk PermissionMode = "dontAsk"
)

// PermissionDecision 表示针对一次权限检查结果
type PermissionDecision struct {
	Action  PermissionAction
	Message string
	Key     string
}

// dangerousCommandPattern 表示一条危险命令检测规则
type dangerousCommandPattern struct {
	Name    string
	Pattern *regexp.Regexp
}

var dangerousCommandPatterns = []dangerousCommandPattern{
	{
		Name:    "rm -rf",
		Pattern: regexp.MustCompile(`\brm\s+-rf\b`),
	},
	{
		Name:    "git push",
		Pattern: regexp.MustCompile(`\bgit\s+push\b`),
	},
	{
		Name:    "git reset --hard",
		Pattern: regexp.MustCompile(`\bgit\s+reset\s+--hard\b`),
	},
	{
		Name:    "sudo",
		Pattern: regexp.MustCompile(`\bsudo\b`),
	},
	{
		Name:    "mkfs",
		Pattern: regexp.MustCompile(`\bmkfs\b`),
	},
	{
		Name:    "write to /dev",
		Pattern: regexp.MustCompile(`>\s*/dev/`),
	},
}

func detectDangerousCommand(command string) (string, bool) {
	for _, rule := range dangerousCommandPatterns {
		if rule.Pattern.MatchString(command) {
			return rule.Name, true
		}
	}
	return "", false
}

// checkPermission 在工具真正执行前进行权限检查。
func CheckPermission(toolName string, input json.RawMessage, mode PermissionMode, rules PermissionRules) PermissionDecision {
	if mode == "" {
		mode = ModeDefault
	}

	switch mode {
	case ModeDefault, ModePlan, ModeAcceptEdits, ModeBypassPermissions, ModeDontAsk:
	default:
		return PermissionDecision{
			Action:  PermissionDeny,
			Message: "unknown permission mode",
		}
	}

	var in struct {
		Command  string `json:"command"`
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return PermissionDecision{
			Action:  PermissionDeny,
			Message: fmt.Sprintf("invalid tool input: %v", err),
		}
	}

	var target string
	switch toolName {
	case "bash":
		target = in.Command
		if strings.TrimSpace(target) == "" {
			return PermissionDecision{
				Action:  PermissionDeny,
				Message: "command is required",
			}
		}
	case "read_file", "write_file", "edit_file":
		target = in.FilePath
		if target == "" {
			return PermissionDecision{
				Action:  PermissionDeny,
				Message: "file path is required",
			}
		}
	case "list_dir", "grep", "find":
		target = in.Path
		if target == "" {
			target = "."
		}
	default:
		return PermissionDecision{
			Action:  PermissionDeny,
			Message: "unknown tool: " + toolName,
		}
	}

	// 文件工具统一使用绝对路径，避免./a.go 和 a.go 绕过规则或者重复询问
	if toolName != "bash" {
		absolute, err := filepath.Abs(target)
		if err != nil {
			return PermissionDecision{
				Action:  PermissionDeny,
				Message: "resolve path: " + err.Error(),
			}
		}
		target = absolute
	}

	// 第一优先级：显示 deny 规则，任何模式都无法绕过
	for _, rule := range rules.Deny {
		if rule.matches(toolName, target) {
			return PermissionDecision{
				Action:  PermissionDeny,
				Message: "denied by permission rule",
			}
		}
	}

	isEdit := toolName == "write_file" || toolName == "edit_file"

	// plan 模式只读，优于 allow 规则和 bypass
	if mode == ModePlan && (isEdit || toolName == "bash") {
		return PermissionDecision{
			Action:  PermissionDeny,
			Message: "blocked in plan mode: " + toolName,
		}
	}

	if mode == ModeBypassPermissions {
		return PermissionDecision{
			Action: PermissionAllow,
		}
	}

	for _, rule := range rules.Allow {
		if rule.matches(toolName, target) {
			return PermissionDecision{
				Action: PermissionAllow,
			}
		}
	}

	if mode == ModeAcceptEdits && isEdit {
		return PermissionDecision{
			Action: PermissionAllow,
		}
	}

	// dontAsk 对应之前表格中的“禁止编辑文件”
	if mode == ModeDontAsk && isEdit {
		return PermissionDecision{
			Action:  PermissionDeny,
			Message: "file edits are blocked in dontAsk mode",
		}
	}

	var message string
	switch toolName {
	case "bash":
		if ruleName, dangerous := detectDangerousCommand(target); dangerous {
			message = fmt.Sprintf("matched %q: %s", ruleName, target)
		}
	case "write_file":
		_, err := os.Stat(target)
		switch {
		case os.IsNotExist(err):
			message = "create file: " + target
		case err != nil:
			return PermissionDecision{
				Action:  PermissionDeny,
				Message: "inspect target: " + err.Error(),
			}
		default:
			// write_file 可以覆盖文件，因此覆盖也要求确认
			message = "overwrite file: " + target
		}
	case "edit_file":
		// 文件是否存在交给 runEdit 检查，原有行为保持不变。
	}

	if message == "" {
		return PermissionDecision{
			Action: PermissionAllow,
		}
	}

	if mode == ModeDontAsk {
		return PermissionDecision{
			Action:  PermissionDeny,
			Message: "auto-denied in dontAsk mode: " + message,
		}
	}

	// 白名单包含完整输入，避免确认一个命令后复用到不同内容
	inputHash := sha256.Sum256(input)
	return PermissionDecision{
		Action:  PermissionConfirm,
		Message: toolName + ": " + message,
		Key:     toolName + "\x00" + target + "\x00" + hex.EncodeToString(inputHash[:]),
	}
}
