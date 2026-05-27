package api

import (
	"errors"
	"net/http"
)

// ErrMissingConfirmation 表示危险操作缺少确认参数。
var ErrMissingConfirmation = errors.New("missing destructive operation confirmation")

// RequireConfirm 校验 destructive API 是否携带 `?confirm=<resource_id>`。
func RequireConfirm(r *http.Request, resourceID string) error {
	if r.URL.Query().Get("confirm") != resourceID {
		return ErrMissingConfirmation
	}
	return nil
}

// WriteConfirmRequired 写入危险操作确认缺失的标准错误响应。
func WriteConfirmRequired(w http.ResponseWriter, r *http.Request, resourceID string) {
	WriteError(w, r, http.StatusPreconditionRequired, "CONFIRM_REQUIRED", "危险操作需要确认参数", map[string]string{
		"confirm": resourceID,
	})
}
