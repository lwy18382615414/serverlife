package nginx

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"

	"serverlite/internal/sshctx"
)

// ParserLister 通过文件系统或 SSH 隧道扫描 Nginx 虚拟主机配置文件。
//
// Dual Mode：每次请求从 ctx 取出 *ssh.Client；存在则通过 SSH 在远端 `find` 与 `cat`，
// 否则使用本地 os.ReadDir / os.ReadFile。
type ParserLister struct {
	availableDir string
	enabledDir   string
}

// NewParserLister 创建指定配置目录的 ParserLister。
func NewParserLister(availableDir, enabledDir string) *ParserLister {
	return &ParserLister{
		availableDir: availableDir,
		enabledDir:   enabledDir,
	}
}

// ListSites 扫描 availableDir 目录下的配置文件，并提取端口、域名、SSL 与代理配置。
func (p *ParserLister) ListSites(ctx context.Context) ([]Site, error) {
	files, err := p.listConfigFiles(ctx, p.availableDir)
	if err != nil {
		return nil, fmt.Errorf("list nginx config dir: %w", err)
	}

	enabledMap := make(map[string]bool)
	if p.enabledDir != "" {
		if enabledFiles, err := p.listConfigFiles(ctx, p.enabledDir); err == nil {
			for _, name := range enabledFiles {
				enabledMap[name] = true
			}
		}
	} else {
		for _, name := range files {
			enabledMap[name] = true
		}
	}

	var sites []Site
	for _, name := range files {
		if strings.HasPrefix(name, ".") {
			continue
		}
		ext := filepath.Ext(name)
		if ext != "" && ext != ".conf" {
			continue
		}

		contentBytes, err := p.readConfigFile(ctx, filepath.ToSlash(filepath.Join(p.availableDir, name)))
		if err != nil {
			continue
		}

		domains, ports, ssl, sslCertPath, proxyPass, root := parseNginxConfig(string(contentBytes))

		siteName := strings.TrimSuffix(name, ".conf")
		if len(domains) > 0 {
			siteName = domains[0]
		}

		sites = append(sites, Site{
			Name:        siteName,
			Filename:    name,
			Domains:     domains,
			Ports:       ports,
			SSL:         ssl,
			SSLCertPath: sslCertPath,
			ProxyPass:   proxyPass,
			Root:        root,
			Enabled:     enabledMap[name],
		})
	}

	return sites, nil
}

// GetSiteConfig 读取指定配置文件的完整源文本内容。
func (p *ParserLister) GetSiteConfig(ctx context.Context, filename string) (string, error) {
	cleanName := filepath.Base(filename)
	if cleanName != filename || cleanName == "." || cleanName == ".." {
		return "", ErrInvalidSiteFilename
	}
	if err := validateConfigFilename(cleanName); err != nil {
		return "", err
	}

	fullPath := filepath.ToSlash(filepath.Join(p.availableDir, cleanName))
	contentBytes, err := p.readConfigFile(ctx, fullPath)
	if err != nil {
		if isNotExistErr(err) {
			return "", ErrSiteNotFound
		}
		return "", fmt.Errorf("read nginx config file: %w", err)
	}
	return string(contentBytes), nil
}

func (p *ParserLister) listConfigFiles(ctx context.Context, dir string) ([]string, error) {
	if client, ok := sshctx.ClientFromContext(ctx); ok {
		return sshListDir(ctx, client, dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		names = append(names, entry.Name())
	}
	return names, nil
}

func (p *ParserLister) readConfigFile(ctx context.Context, fullPath string) ([]byte, error) {
	if client, ok := sshctx.ClientFromContext(ctx); ok {
		return sshReadFile(ctx, client, fullPath)
	}
	return os.ReadFile(filepath.FromSlash(fullPath))
}

func isNotExistErr(err error) bool {
	if err == nil {
		return false
	}
	if os.IsNotExist(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such file") || strings.Contains(msg, "not found")
}

// validateConfigFilename 限制远端文件名只接受 nginx 站点配置常见字符，防止命令注入。
func validateConfigFilename(name string) error {
	if name == "" || len(name) > 255 {
		return ErrInvalidSiteFilename
	}
	for _, char := range name {
		switch {
		case char >= 'a' && char <= 'z':
		case char >= 'A' && char <= 'Z':
		case char >= '0' && char <= '9':
		case char == '.' || char == '-' || char == '_':
		default:
			return ErrInvalidSiteFilename
		}
	}
	return nil
}

// sshListDir 在远端执行 `find <dir> -maxdepth 1 -type f -printf '%f\n'`，返回文件名列表。
func sshListDir(ctx context.Context, client *ssh.Client, dir string) ([]string, error) {
	output, err := runSSH(ctx, client, fmt.Sprintf("find %s -maxdepth 1 -type f -printf '%%f\\n'", shellQuote(dir)))
	if err != nil {
		return nil, err
	}
	var names []string
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		name := strings.TrimSpace(scanner.Text())
		if name != "" {
			names = append(names, name)
		}
	}
	return names, scanner.Err()
}

// sshReadFile 在远端执行 `cat -- <path>`，读取文件内容。
func sshReadFile(ctx context.Context, client *ssh.Client, path string) ([]byte, error) {
	return runSSH(ctx, client, fmt.Sprintf("cat -- %s", shellQuote(path)))
}

func runSSH(ctx context.Context, client *ssh.Client, command string) ([]byte, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("open ssh session: %w", err)
	}
	defer session.Close()
	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr
	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()
	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGTERM)
		return stdout.Bytes(), fmt.Errorf("ssh run %s: %w", command, ctx.Err())
	case err := <-done:
		if err != nil {
			return stdout.Bytes(), fmt.Errorf("ssh run %s: %w (stderr: %s)", command, err, strings.TrimSpace(stderr.String()))
		}
		return stdout.Bytes(), nil
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// parseNginxConfig 解析 Nginx 单个 server 块文本并抽取字段。
func parseNginxConfig(content string) (domains []string, ports []int, ssl bool, sslCertPath string, proxyPass []string, root string) {
	lines := strings.Split(content, "\n")

	portMap := make(map[int]bool)
	domainMap := make(map[string]bool)
	proxyMap := make(map[string]bool)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || !strings.HasSuffix(line, ";") {
			continue
		}
		line = strings.TrimSuffix(line, ";")

		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}

		directive := parts[0]
		args := parts[1:]

		switch directive {
		case "listen":
			for _, arg := range args {
				if arg == "ssl" {
					ssl = true
				}
			}
			listenStr := args[0]
			if idx := strings.LastIndex(listenStr, ":"); idx != -1 {
				listenStr = listenStr[idx+1:]
			}
			var port int
			if _, err := fmt.Sscanf(listenStr, "%d", &port); err == nil && port > 0 {
				portMap[port] = true
			}
		case "server_name":
			for _, arg := range args {
				if arg != "_" && arg != "" {
					domainMap[arg] = true
				}
			}
		case "ssl_certificate":
			sslCertPath = args[0]
			ssl = true
		case "proxy_pass":
			proxyMap[args[0]] = true
		case "root":
			root = args[0]
		}
	}

	for p := range portMap {
		ports = append(ports, p)
	}
	for d := range domainMap {
		domains = append(domains, d)
	}
	for pr := range proxyMap {
		proxyPass = append(proxyPass, pr)
	}
	return
}

// UpdateSiteConfig 更新指定的虚拟主机站点配置文件内容，并在远端 SSH 模式下执行语法校验和重载。
func (p *ParserLister) UpdateSiteConfig(ctx context.Context, filename string, content string) error {
	filename = filepath.Base(filename)
	if err := validateConfigFilename(filename); err != nil {
		return err
	}

	fullPath := filepath.ToSlash(filepath.Join(p.availableDir, filename))

	if client, ok := sshctx.ClientFromContext(ctx); ok {
		// 远程 SSH 模式下安全写入和验证
		// 1. 读取原配置用于出错时回退 (若文件不存在，则回退动作为删除)
		var originalContent []byte
		var exists bool
		if original, err := sshReadFile(ctx, client, fullPath); err == nil {
			originalContent = original
			exists = true
		}

		// 2. 使用 base64 编码写入新配置以避免 shell 字符转义问题
		encoded := base64.StdEncoding.EncodeToString([]byte(content))
		writeCmd := fmt.Sprintf("echo -n %s | base64 -d > %s", shellQuote(encoded), shellQuote(fullPath))
		if _, err := runSSH(ctx, client, writeCmd); err != nil {
			return fmt.Errorf("write remote config: %w", err)
		}

		// 3. 执行 nginx -t 语法校验
		if _, err := runSSH(ctx, client, "nginx -t"); err != nil {
			// 校验失败！回退操作并返回错误
			if exists {
				rollbackEncoded := base64.StdEncoding.EncodeToString(originalContent)
				rollbackCmd := fmt.Sprintf("echo -n %s | base64 -d > %s", shellQuote(rollbackEncoded), shellQuote(fullPath))
				_, _ = runSSH(ctx, client, rollbackCmd)
			} else {
				// 之前不存在，回退动作是删除
				_, _ = runSSH(ctx, client, fmt.Sprintf("rm -f -- %s", shellQuote(fullPath)))
			}
			return fmt.Errorf("nginx config test failed: %w", err)
		}

		// 4. 重载 Nginx
		_, _ = runSSH(ctx, client, "systemctl reload nginx")
		return nil
	}

	// 本地模式
	localPath := filepath.FromSlash(fullPath)
	var originalContent []byte
	var exists bool
	if original, err := os.ReadFile(localPath); err == nil {
		originalContent = original
		exists = true
	}

	if err := os.WriteFile(localPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("write local config: %w", err)
	}

	// 本地有 nginx 命令则执行校验
	if _, err := exec.LookPath("nginx"); err == nil {
		cmd := exec.CommandContext(ctx, "nginx", "-t")
		if err := cmd.Run(); err != nil {
			if exists {
				_ = os.WriteFile(localPath, originalContent, 0644)
			} else {
				_ = os.Remove(localPath)
			}
			return fmt.Errorf("local nginx config test failed: %w", err)
		}

		if _, err := exec.LookPath("systemctl"); err == nil {
			_ = exec.CommandContext(ctx, "systemctl", "reload", "nginx").Run()
		}
	}
	return nil
}

// DeleteSite 删除指定的虚拟主机站点配置文件，并自动重载。
func (p *ParserLister) DeleteSite(ctx context.Context, filename string) error {
	filename = filepath.Base(filename)
	if err := validateConfigFilename(filename); err != nil {
		return err
	}

	availPath := filepath.ToSlash(filepath.Join(p.availableDir, filename))
	var enabledPath string
	if p.enabledDir != "" {
		enabledPath = filepath.ToSlash(filepath.Join(p.enabledDir, filename))
	}

	if client, ok := sshctx.ClientFromContext(ctx); ok {
		// 远程 SSH 模式下删除与验证
		// 1. 读取原配置用于出错时回退
		originalContent, err := sshReadFile(ctx, client, availPath)
		if err != nil {
			if isNotExistErr(err) {
				return ErrSiteNotFound
			}
			return fmt.Errorf("read nginx config: %w", err)
		}

		// 检查 enabled 链接是否存在
		var linkExists bool
		if p.enabledDir != "" {
			testLinkCmd := fmt.Sprintf("test -L %s || test -f %s", shellQuote(enabledPath), shellQuote(enabledPath))
			if _, err := runSSH(ctx, client, testLinkCmd); err == nil {
				linkExists = true
			}
		}

		// 2. 执行删除
		deleteCmd := fmt.Sprintf("rm -f -- %s", shellQuote(availPath))
		if p.enabledDir != "" {
			deleteCmd += fmt.Sprintf(" %s", shellQuote(enabledPath))
		}
		if _, err := runSSH(ctx, client, deleteCmd); err != nil {
			return fmt.Errorf("remote delete config: %w", err)
		}

		// 3. 执行 nginx -t 校验
		if _, err := runSSH(ctx, client, "nginx -t"); err != nil {
			// 校验失败！恢复文件
			encoded := base64.StdEncoding.EncodeToString(originalContent)
			restoreCmd := fmt.Sprintf("echo -n %s | base64 -d > %s", shellQuote(encoded), shellQuote(availPath))
			_, _ = runSSH(ctx, client, restoreCmd)

			if linkExists && p.enabledDir != "" {
				// 重新创建软链接
				linkCmd := fmt.Sprintf("ln -s -- %s %s", shellQuote(availPath), shellQuote(enabledPath))
				_, _ = runSSH(ctx, client, linkCmd)
			}
			return fmt.Errorf("nginx config test failed: %w", err)
		}

		// 4. 重载 Nginx
		_, _ = runSSH(ctx, client, "systemctl reload nginx")
		return nil
	}

	// 本地模式
	localAvailPath := filepath.FromSlash(availPath)
	originalContent, err := os.ReadFile(localAvailPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrSiteNotFound
		}
		return fmt.Errorf("read local config: %w", err)
	}

	var linkExists bool
	var localEnabledPath string
	if p.enabledDir != "" {
		localEnabledPath = filepath.FromSlash(enabledPath)
		if _, err := os.Lstat(localEnabledPath); err == nil {
			linkExists = true
		}
	}

	if err := os.Remove(localAvailPath); err != nil {
		return fmt.Errorf("remove local avail config: %w", err)
	}
	if linkExists {
		_ = os.Remove(localEnabledPath)
	}

	// 语法校验与恢复
	if _, err := exec.LookPath("nginx"); err == nil {
		cmd := exec.CommandContext(ctx, "nginx", "-t")
		if err := cmd.Run(); err != nil {
			// 恢复
			_ = os.WriteFile(localAvailPath, originalContent, 0644)
			if linkExists && p.enabledDir != "" {
				_ = os.Symlink(localAvailPath, localEnabledPath)
			}
			return fmt.Errorf("local nginx config test failed: %w", err)
		}

		if _, err := exec.LookPath("systemctl"); err == nil {
			_ = exec.CommandContext(ctx, "systemctl", "reload", "nginx").Run()
		}
	}

	return nil
}
