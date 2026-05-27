package api

import (
	"encoding/json"
	"net/http"
)

// Page 描述游标分页结果。
type Page struct {
	Cursor  string `json:"cursor,omitempty"`
	HasMore bool   `json:"has_more"`
}

// SuccessResponse 是 API 成功响应的统一 envelope。
type SuccessResponse struct {
	Data any   `json:"data"`
	Page *Page `json:"page,omitempty"`
}

// ErrorResponse 是 API 错误响应的统一 envelope。
type ErrorResponse struct {
	Error APIError `json:"error"`
}

// APIError 描述客户端可消费的错误信息。
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// WriteData 写入统一成功响应。
func WriteData(w http.ResponseWriter, _ *http.Request, status int, data any) {
	writeJSON(w, status, SuccessResponse{Data: data})
}

// WriteList 写入带 Page 信息的成功响应，用于游标分页列表接口。
func WriteList(w http.ResponseWriter, _ *http.Request, status int, data any, page Page) {
	writeJSON(w, status, SuccessResponse{Data: data, Page: &page})
}

// WriteError 写入统一错误响应。
func WriteError(w http.ResponseWriter, _ *http.Request, status int, code string, message string, details any) {
	writeJSON(w, status, ErrorResponse{
		Error: APIError{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		panic(err)
	}
}
