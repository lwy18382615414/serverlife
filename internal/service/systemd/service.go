package systemd

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Service 是 systemd 单元查询的业务层，对入参做规范化与校验。
type Service struct {
	lister Lister
}

// NewService 创建 Service。lister 不可为 nil。
func NewService(lister Lister) *Service {
	if lister == nil {
		return nil
	}
	return &Service{lister: lister}
}

// ListUnits 返回 service 单元列表。
func (s *Service) ListUnits(ctx context.Context, filter StateFilter) ([]Unit, error) {
	if s == nil {
		return nil, ErrListerUnavailable
	}
	if !ValidStateFilter(filter) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidUnitName, string(filter))
	}
	return s.lister.ListUnits(ctx, filter)
}

// ShowUnit 返回单元详情。Name 不带 `.service` 时自动补全；包含其他类型后缀
// （.timer/.socket 等）的请求保留原样以便错误返回 ErrUnitNotFound 而不是误改名。
func (s *Service) ShowUnit(ctx context.Context, name string) (UnitDetail, error) {
	if s == nil {
		return UnitDetail{}, ErrListerUnavailable
	}
	normalized, err := normalizeServiceName(name)
	if err != nil {
		return UnitDetail{}, err
	}
	detail, err := s.lister.ShowUnit(ctx, normalized)
	if err != nil {
		if errors.Is(err, ErrUnitNotFound) {
			return UnitDetail{}, err
		}
		return UnitDetail{}, fmt.Errorf("show unit: %w", err)
	}
	if detail.Name == "" {
		detail.Name = normalized
	}
	return detail, nil
}

// normalizeServiceName 规范化用户传入的单元名。
// - 去除空白；
// - 若不带 `.` 后缀，默认补 `.service`；
// - 允许 `.service` / `.timer` / `.socket` / `.target` 等已带后缀的输入。
func normalizeServiceName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrInvalidUnitName
	}
	if !strings.Contains(name, ".") {
		name = name + ".service"
	}
	if err := validateUnitName(name); err != nil {
		return "", err
	}
	return name, nil
}

// ControlUnit 对指定服务单元执行 start/stop/restart 控制操作。
func (s *Service) ControlUnit(ctx context.Context, name string, action string) error {
	if s == nil {
		return ErrListerUnavailable
	}
	normalized, err := normalizeServiceName(name)
	if err != nil {
		return err
	}
	return s.lister.ControlUnit(ctx, normalized, action)
}
