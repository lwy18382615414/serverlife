package systemd

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

// runSSHCommand 通过 *ssh.Client 在远端执行 systemctl 等命令。
//
// 参数校验已由调用方完成（unit name / state filter 等），这里只负责拼接安全的 shell 调用：
//   - 命令名固定为可执行文件名（"systemctl"），不接受用户输入；
//   - 所有参数通过 shellQuote 单引号转义，杜绝拼接式命令注入。
func runSSHCommand(ctx context.Context, client *ssh.Client, name string, args ...string) ([]byte, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("open ssh session: %w", err)
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	cmdLine := buildRemoteCommand(name, args)
	done := make(chan error, 1)
	go func() {
		done <- session.Run(cmdLine)
	}()

	select {
	case <-ctx.Done():
		// 触发远端中断：尽量发 SIGTERM；忽略错误，确保上层及时返回。
		_ = session.Signal(ssh.SIGTERM)
		return stdout.Bytes(), fmt.Errorf("ssh run %s: %w", cmdLine, ctx.Err())
	case err := <-done:
		if err != nil {
			return stdout.Bytes(), fmt.Errorf("ssh run %s: %w (stderr: %s)", cmdLine, err, strings.TrimSpace(stderr.String()))
		}
		return stdout.Bytes(), nil
	}
}

func buildRemoteCommand(name string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, shellQuote(name))
	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}
	return strings.Join(parts, " ")
}

// shellQuote 用单引号包裹参数并对内部单引号做转义，等价于 POSIX shell 的强引用。
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
