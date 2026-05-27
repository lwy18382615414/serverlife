package api

import "net/http"

// HealthResponse 是健康检查接口返回的最小运行状态。
type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// HealthHandler 返回无需认证的健康检查 handler，仅暴露服务存活状态。
func HealthHandler(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		WriteData(w, r, http.StatusOK, HealthResponse{
			Status:  "ok",
			Version: version,
		})
	}
}
