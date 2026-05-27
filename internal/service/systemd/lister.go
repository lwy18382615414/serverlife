package systemd

import (
	"context"
	"errors"
)

// 公共错误。
var (
	// ErrUnitNotFound 表示请求的单元在 systemd 中不存在或未加载。
	ErrUnitNotFound = errors.New("unit not found")
	// ErrInvalidUnitName 表示单元名不合法（含空格、目录穿越等）。
	ErrInvalidUnitName = errors.New("invalid unit name")
	// ErrListerUnavailable 表示底层 lister 当前不可用（例如未安装 systemctl）。
	ErrListerUnavailable = errors.New("lister unavailable")
)

// Lister 是 systemd 单元的底层数据源抽象。
type Lister interface {
	// ListUnits 返回所有 .service 单元概要，可按 StateFilter 过滤。
	ListUnits(ctx context.Context, filter StateFilter) ([]Unit, error)
	// ShowUnit 返回单个单元的详情；找不到时返回 ErrUnitNotFound。
	ShowUnit(ctx context.Context, name string) (UnitDetail, error)
	// ControlUnit 对指定的单元执行控制操作（如 "start", "stop", "restart" 等）。
	ControlUnit(ctx context.Context, name string, action string) error
}
