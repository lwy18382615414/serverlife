// Package systemd 提供 systemd service 单元的只读视图。
//
// 设计要点：
//   - 部署目标是 Linux，但开发机可能是 Windows / macOS，故抽象 Lister 接口，
//     提供 FixtureLister（内置 demo 数据）和 SystemctlLister（生产）两种实现。
//   - 当前阶段（roadmap #2）只暴露查询，不暴露重启/重载等写动作；写动作放到
//     roadmap #3 与审计日志联动。
package systemd

import "time"

// ActiveState 是 systemd ActiveState 字段的命名子集。
const (
	ActiveStateActive       = "active"
	ActiveStateInactive     = "inactive"
	ActiveStateFailed       = "failed"
	ActiveStateActivating   = "activating"
	ActiveStateDeactivating = "deactivating"
	ActiveStateReloading    = "reloading"
)

// Unit 是 systemd service 单元的概要信息。
type Unit struct {
	// Name 是单元名，例如 "nginx.service"。
	Name string
	// Description 是单元描述。
	Description string
	// LoadState 反映单元是否被成功加载，例如 "loaded" / "not-found" / "masked"。
	LoadState string
	// ActiveState 是高层状态，例如 "active" / "inactive" / "failed"。
	ActiveState string
	// SubState 是更细的子状态，例如 "running" / "dead" / "exited"。
	SubState string
}

// UnitDetail 在 Unit 之外补充详情字段，对应 `systemctl show` 的输出。
type UnitDetail struct {
	Unit
	// UnitFileState 是单元文件状态，例如 "enabled" / "disabled" / "static"。
	// 列表查询不返回该字段；详情查询通过 `systemctl show` 取。
	UnitFileState string
	// FragmentPath 是单元文件路径。
	FragmentPath string
	// MainPID 是主进程 PID，未启动时为 0。
	MainPID int
	// StartedAt 是上一次进入 active 的时间，零值表示从未启动或未知。
	StartedAt time.Time
	// DocURLs 是单元 Documentation= 指定的文档地址。
	DocURLs []string
	// Triggers 是触发该单元的其他单元（timer/socket/path/...）。
	Triggers []string
	// Properties 留存原始 key=value 属性，方便排错与未来扩展。
	Properties map[string]string
}

// StateFilter 描述列表查询的状态过滤选项。
type StateFilter string

const (
	// StateFilterAll 不过滤。
	StateFilterAll StateFilter = ""
	// StateFilterRunning 仅返回 active 且 SubState=running 的单元。
	StateFilterRunning StateFilter = "running"
	// StateFilterFailed 仅返回 ActiveState=failed 的单元。
	StateFilterFailed StateFilter = "failed"
	// StateFilterInactive 仅返回 ActiveState=inactive 的单元。
	StateFilterInactive StateFilter = "inactive"
)

// ValidStateFilter 判断过滤值是否合法。
func ValidStateFilter(filter StateFilter) bool {
	switch filter {
	case StateFilterAll, StateFilterRunning, StateFilterFailed, StateFilterInactive:
		return true
	}
	return false
}
