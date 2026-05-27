package systemd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"serverlite/internal/sshctx"
)

// SystemctlLister 通过执行 `systemctl` 命令读取数据。
//
// Dual Mode（双模执行）：
//   - 当 ctx 携带 *ssh.Client 时，通过 SSH 会话在远端执行 `systemctl`；
//   - 否则使用本地 exec.CommandContext。
type SystemctlLister struct {
	binary string
	// runner 抽象 cmd 执行便于测试。
	runner commandRunner
}

// commandRunner 执行 systemctl 命令并返回标准输出。
type commandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// NewSystemctlLister 返回 lister 实例。
// 本地 systemctl 不存在不再视为错误：远程模式下不需要本地 systemctl，
// 拨号到远端 Linux 即可执行；当 ctx 未携带 SSH 客户端时回退到本地查找。
func NewSystemctlLister() (*SystemctlLister, error) {
	binary := "systemctl"
	if path, err := exec.LookPath("systemctl"); err == nil {
		binary = path
	}
	return &SystemctlLister{binary: binary, runner: dualModeCommand}, nil
}

// dualModeCommand 是默认的命令执行器：ctx 含 SSH 客户端走远端，否则走本地。
func dualModeCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	if client, ok := sshctx.ClientFromContext(ctx); ok {
		return runSSHCommand(ctx, client, name, args...)
	}
	return execCommand(ctx, name, args...)
}

func execCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), fmt.Errorf("%s %s: %w (stderr: %s)", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// ListUnits 调用 `systemctl list-units --type=service --all --output=json`。
func (s *SystemctlLister) ListUnits(ctx context.Context, filter StateFilter) ([]Unit, error) {
	if !ValidStateFilter(filter) {
		return nil, ErrInvalidUnitName
	}
	output, err := s.runner(ctx, s.binary,
		"list-units", "--type=service", "--all",
		"--no-pager", "--no-legend", "--output=json", "--plain",
	)
	if err != nil {
		return nil, fmt.Errorf("list units: %w", err)
	}
	units, err := parseListUnitsJSON(output)
	if err != nil {
		return nil, err
	}
	result := make([]Unit, 0, len(units))
	for _, unit := range units {
		if matchStateFilter(unit, filter) {
			result = append(result, unit)
		}
	}
	return result, nil
}

// ShowUnit 调用 `systemctl show <unit>`，解析 key=value 输出。
func (s *SystemctlLister) ShowUnit(ctx context.Context, name string) (UnitDetail, error) {
	if err := validateUnitName(name); err != nil {
		return UnitDetail{}, err
	}
	output, err := s.runner(ctx, s.binary, "show", name, "--no-pager")
	if err != nil {
		return UnitDetail{}, fmt.Errorf("show unit: %w", err)
	}
	detail, err := parseShowOutput(output)
	if err != nil {
		return UnitDetail{}, err
	}
	if detail.LoadState == "not-found" || detail.LoadState == "" {
		return UnitDetail{}, ErrUnitNotFound
	}
	return detail, nil
}

type listUnitsRow struct {
	Unit        string `json:"unit"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
}

func parseListUnitsJSON(raw []byte) ([]Unit, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, nil
	}
	var rows []listUnitsRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("parse list-units output: %w", err)
	}
	units := make([]Unit, 0, len(rows))
	for _, row := range rows {
		units = append(units, Unit{
			Name:        row.Unit,
			Description: row.Description,
			LoadState:   row.Load,
			ActiveState: row.Active,
			SubState:    row.Sub,
		})
	}
	return units, nil
}

func parseShowOutput(raw []byte) (UnitDetail, error) {
	detail := UnitDetail{Properties: map[string]string{}}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	// `systemctl show` 单行可能很长（含整段 environment），放宽缓冲区。
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		detail.Properties[key] = value
		switch key {
		case "Id":
			detail.Name = value
		case "Description":
			detail.Description = value
		case "LoadState":
			detail.LoadState = value
		case "ActiveState":
			detail.ActiveState = value
		case "SubState":
			detail.SubState = value
		case "UnitFileState":
			detail.UnitFileState = value
		case "FragmentPath":
			detail.FragmentPath = value
		case "MainPID":
			pid, err := strconv.Atoi(value)
			if err == nil {
				detail.MainPID = pid
			}
		case "ActiveEnterTimestamp":
			if t, err := parseSystemctlTime(value); err == nil {
				detail.StartedAt = t
			}
		case "Documentation":
			detail.DocURLs = splitFields(value)
		case "TriggeredBy":
			detail.Triggers = splitFields(value)
		}
	}
	if err := scanner.Err(); err != nil {
		return UnitDetail{}, fmt.Errorf("read show output: %w", err)
	}
	return detail, nil
}

// systemctl 输出的时间戳格式形如 "Mon 2026-05-26 08:30:12 UTC"，或在某些字段为空。
func parseSystemctlTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "n/a" {
		return time.Time{}, errors.New("empty timestamp")
	}
	for _, layout := range []string{
		"Mon 2006-01-02 15:04:05 MST",
		"2006-01-02 15:04:05 MST",
	} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized timestamp: %q", value)
}

func splitFields(value string) []string {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// validateUnitName 阻止注入字符与目录穿越；只接受 systemd 合法字符。
func validateUnitName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 256 {
		return ErrInvalidUnitName
	}
	for _, char := range name {
		switch {
		case char >= 'a' && char <= 'z':
		case char >= 'A' && char <= 'Z':
		case char >= '0' && char <= '9':
		case char == '.' || char == '-' || char == '_' || char == '@' || char == ':' || char == '\\':
		default:
			return ErrInvalidUnitName
		}
	}
	return nil
}

// ControlUnit 对指定的单元执行控制操作（如 "start", "stop", "restart" 等）。
func (s *SystemctlLister) ControlUnit(ctx context.Context, name string, action string) error {
	if err := validateUnitName(name); err != nil {
		return err
	}
	switch action {
	case "start", "stop", "restart":
	default:
		return fmt.Errorf("invalid systemd action: %q", action)
	}
	_, err := s.runner(ctx, s.binary, action, name)
	return err
}
