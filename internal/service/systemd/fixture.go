package systemd

import (
	"context"
	"fmt"
	"time"
)

// FixtureLister 返回内置的 demo 数据，用于本地开发或非 Linux 环境。
// 不要在生产环境启用——FixtureLister 不会读取真实系统状态。
type FixtureLister struct {
	units   []Unit
	details map[string]UnitDetail
}

// NewFixtureLister 构造内置的 demo Lister。
func NewFixtureLister() *FixtureLister {
	units := []Unit{
		{Name: "nginx.service", Description: "High performance web server", LoadState: "loaded", ActiveState: ActiveStateActive, SubState: "running"},
		{Name: "ssh.service", Description: "OpenBSD Secure Shell server", LoadState: "loaded", ActiveState: ActiveStateActive, SubState: "running"},
		{Name: "metrics-agent.service", Description: "ServerLite metrics agent", LoadState: "loaded", ActiveState: ActiveStateFailed, SubState: "failed"},
		{Name: "backup-worker.service", Description: "Daily backup worker", LoadState: "loaded", ActiveState: ActiveStateInactive, SubState: "dead"},
		{Name: "postgresql.service", Description: "PostgreSQL relational database", LoadState: "loaded", ActiveState: ActiveStateActive, SubState: "running"},
	}
	details := map[string]UnitDetail{
		"nginx.service": {
			Unit:          units[0],
			UnitFileState: "enabled",
			FragmentPath:  "/lib/systemd/system/nginx.service",
			MainPID:       1240,
			StartedAt:     time.Date(2026, 5, 26, 8, 30, 0, 0, time.UTC),
			DocURLs:       []string{"man:nginx(8)"},
		},
		"ssh.service": {
			Unit:          units[1],
			UnitFileState: "enabled",
			FragmentPath:  "/lib/systemd/system/ssh.service",
			MainPID:       890,
			StartedAt:     time.Date(2026, 5, 26, 8, 28, 0, 0, time.UTC),
		},
		"metrics-agent.service": {
			Unit:          units[2],
			UnitFileState: "enabled",
			FragmentPath:  "/etc/systemd/system/metrics-agent.service",
			MainPID:       0,
		},
		"backup-worker.service": {
			Unit:          units[3],
			UnitFileState: "disabled",
			FragmentPath:  "/etc/systemd/system/backup-worker.service",
			Triggers:      []string{"backup-worker.timer"},
		},
		"postgresql.service": {
			Unit:          units[4],
			UnitFileState: "enabled",
			FragmentPath:  "/lib/systemd/system/postgresql.service",
			MainPID:       1532,
			StartedAt:     time.Date(2026, 5, 26, 8, 29, 0, 0, time.UTC),
		},
	}
	return &FixtureLister{units: units, details: details}
}

// ListUnits 返回 demo 数据。
func (f *FixtureLister) ListUnits(_ context.Context, filter StateFilter) ([]Unit, error) {
	if !ValidStateFilter(filter) {
		return nil, ErrInvalidUnitName
	}
	result := make([]Unit, 0, len(f.units))
	for _, unit := range f.units {
		if matchStateFilter(unit, filter) {
			result = append(result, unit)
		}
	}
	return result, nil
}

// ShowUnit 返回 demo 详情。
func (f *FixtureLister) ShowUnit(_ context.Context, name string) (UnitDetail, error) {
	detail, ok := f.details[name]
	if !ok {
		return UnitDetail{}, ErrUnitNotFound
	}
	return detail, nil
}

func matchStateFilter(unit Unit, filter StateFilter) bool {
	switch filter {
	case StateFilterAll:
		return true
	case StateFilterRunning:
		return unit.ActiveState == ActiveStateActive && unit.SubState == "running"
	case StateFilterFailed:
		return unit.ActiveState == ActiveStateFailed
	case StateFilterInactive:
		return unit.ActiveState == ActiveStateInactive
	}
	return false
}

// ControlUnit 对指定的单元执行控制操作（在内存中模拟更新）。
func (f *FixtureLister) ControlUnit(_ context.Context, name string, action string) error {
	if err := validateUnitName(name); err != nil {
		return err
	}

	detail, ok := f.details[name]
	if !ok {
		return ErrUnitNotFound
	}

	switch action {
	case "start":
		detail.ActiveState = ActiveStateActive
		detail.SubState = "running"
		detail.Unit.ActiveState = ActiveStateActive
		detail.Unit.SubState = "running"
	case "stop":
		detail.ActiveState = ActiveStateInactive
		detail.SubState = "dead"
		detail.Unit.ActiveState = ActiveStateInactive
		detail.Unit.SubState = "dead"
	case "restart":
		detail.ActiveState = ActiveStateActive
		detail.SubState = "running"
		detail.Unit.ActiveState = ActiveStateActive
		detail.Unit.SubState = "running"
		detail.StartedAt = time.Now()
	default:
		return fmt.Errorf("invalid systemd action: %q", action)
	}

	// 写回 map
	f.details[name] = detail

	// 更新 units slice
	for i, u := range f.units {
		if u.Name == name {
			f.units[i] = detail.Unit
			break
		}
	}

	return nil
}
