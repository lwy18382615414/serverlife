package nginx

import (
	"context"
	"errors"
)

var (
	// ErrSiteNotFound 表示指定的虚拟主机站点配置文件不存在。
	ErrSiteNotFound = errors.New("site not found")
	// ErrInvalidSiteFilename 表示虚拟主机站点文件名不合法。
	ErrInvalidSiteFilename = errors.New("invalid site filename")
)

// Site 描述从 Nginx 配置文件中解析出的虚拟主机站点信息。
type Site struct {
	Name        string   `json:"name"`          // 站点标识名（通常为主域名或配置名）
	Filename    string   `json:"filename"`      // 配置文件名称
	Domains     []string `json:"domains"`       // 绑定的域名列表 (server_name)
	Ports       []int    `json:"ports"`         // 监听的端口列表 (listen)
	SSL         bool     `json:"ssl"`           // 是否启用了 SSL (HTTPS)
	SSLCertPath string   `json:"ssl_cert_path"` // 证书文件路径
	ProxyPass   []string `json:"proxy_pass"`    // 后端反向代理目标地址列表
	Root        string   `json:"root"`          // 静态根目录路径
	Enabled     bool     `json:"enabled"`       // 是否已启用（通常在 sites-enabled 中存在链接即为启用）
}

// Lister 定义读取与写入 Nginx 虚拟主机配置的接口。
type Lister interface {
	// ListSites 获取所有配置的虚拟主机站点概要信息。
	ListSites(ctx context.Context) ([]Site, error)
	// GetSiteConfig 获取指定虚拟主机配置文件的完整源文本内容。
	GetSiteConfig(ctx context.Context, filename string) (string, error)

	// 新增写入/删除操作
	UpdateSiteConfig(ctx context.Context, filename string, content string) error
	DeleteSite(ctx context.Context, filename string) error
}
