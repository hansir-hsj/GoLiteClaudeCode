package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func runBash(ctx context.Context, input json.RawMessage) (string, error) {
	var in struct {
		Command string `json:"command"`
		Timeout int    `json:"timeout"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.Command) == "" {
		return "", fmt.Errorf("command is required")
	}
	if in.Timeout <= 0 {
		in.Timeout = 30
	}

	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(in.Timeout)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "bash", "-c", in.Command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 100 * time.Millisecond

	out, err := cmd.CombinedOutput()
	text := string(out)

	if ctx.Err() != nil {
		return text, fmt.Errorf("command canceled")
	}
	if cmdCtx.Err() == context.DeadlineExceeded {
		return text, fmt.Errorf("command timed out after %ds", in.Timeout)
	}
	if err != nil {
		if cmd.ProcessState != nil {
			return fmt.Sprintf("exit %d\n%s", cmd.ProcessState.ExitCode(), text), nil
		}
		return "", fmt.Errorf("bash failed: %w", err)
	}
	if text == "" {
		return "(no output)", nil
	}
	return text, nil
}
