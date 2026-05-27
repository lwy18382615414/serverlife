package nginx

import (
	"context"
	"path/filepath"
	"strings"
)

// FixtureLister 提供静态的模拟 Nginx 站点配置数据，供本地开发和测试使用。
type FixtureLister struct {
	sites   []Site
	configs map[string]string
}

// NewFixtureLister 创建一个带有预设数据的 FixtureLister。
func NewFixtureLister() *FixtureLister {
	sList := []Site{
		{
			Name:        "example.com",
			Filename:    "example.com.conf",
			Domains:     []string{"example.com", "www.example.com"},
			Ports:       []int{80, 443},
			SSL:         true,
			SSLCertPath: "/etc/letsencrypt/live/example.com/fullchain.pem",
			Root:        "/var/www/example",
			Enabled:     true,
		},
		{
			Name:        "api.example.com",
			Filename:    "api.example.com.conf",
			Domains:     []string{"api.example.com"},
			Ports:       []int{80, 443},
			SSL:         true,
			SSLCertPath: "/etc/letsencrypt/live/api.example.com/fullchain.pem",
			ProxyPass:   []string{"http://127.0.0.1:9090"},
			Enabled:     true,
		},
		{
			Name:      "dev.local",
			Filename:  "dev.local.conf",
			Domains:   []string{"dev.local", "test.local"},
			Ports:     []int{80},
			SSL:       false,
			ProxyPass: []string{"http://127.0.0.1:3000"},
			Enabled:   true,
		},
		{
			Name:     "old.example.com",
			Filename: "old.example.com.conf",
			Domains:  []string{"old.example.com"},
			Ports:    []int{80},
			SSL:      false,
			Root:     "/var/www/old",
			Enabled:  false,
		},
	}

	configs := make(map[string]string)
	
	configs["example.com.conf"] = strings.TrimSpace(`
server {
    listen 80;
    listen 443 ssl http2;
    server_name example.com www.example.com;

    ssl_certificate /etc/letsencrypt/live/example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/example.com/privkey.pem;

    root /var/www/example;
    index index.html index.htm;

    location / {
        try_files $uri $uri/ =404;
    }
}
`)

	configs["api.example.com.conf"] = strings.TrimSpace(`
server {
    listen 80;
    listen 443 ssl http2;
    server_name api.example.com;

    ssl_certificate /etc/letsencrypt/live/api.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/api.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:9090;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
`)

	configs["dev.local.conf"] = strings.TrimSpace(`
server {
    listen 80;
    server_name dev.local test.local;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection 'upgrade';
        proxy_set_header Host $host;
        proxy_cache_bypass $http_upgrade;
    }
}
`)

	configs["old.example.com.conf"] = strings.TrimSpace(`
server {
    listen 80;
    server_name old.example.com;

    root /var/www/old;
    
    location / {
        rewrite ^/(.*)$ https://example.com/$1 permanent;
    }
}
`)

	return &FixtureLister{
		sites:   sList,
		configs: configs,
	}
}

// ListSites 列出所有模拟的虚拟主机站点。
func (f *FixtureLister) ListSites(ctx context.Context) ([]Site, error) {
	return f.sites, nil
}

// GetSiteConfig 获取指定站点的模拟配置文件文本内容。
func (f *FixtureLister) GetSiteConfig(ctx context.Context, filename string) (string, error) {
	config, ok := f.configs[filename]
	if !ok {
		return "", ErrSiteNotFound
	}
	return config, nil
}

// UpdateSiteConfig 模拟更新站点配置文件并重新解析。
func (f *FixtureLister) UpdateSiteConfig(_ context.Context, filename string, content string) error {
	filename = filepath.Base(filename)
	if err := validateConfigFilename(filename); err != nil {
		return err
	}

	// 存入内存
	f.configs[filename] = strings.TrimSpace(content)

	// 解析出新的 Site
	domains, ports, ssl, sslCertPath, proxyPass, root := parseNginxConfig(content)
	siteName := strings.TrimSuffix(filename, ".conf")
	if len(domains) > 0 {
		siteName = domains[0]
	}

	newSite := Site{
		Name:        siteName,
		Filename:    filename,
		Domains:     domains,
		Ports:       ports,
		SSL:         ssl,
		SSLCertPath: sslCertPath,
		ProxyPass:   proxyPass,
		Root:        root,
		Enabled:     true, // 默认开启
	}

	// 更新 sites 数组
	found := false
	for i, s := range f.sites {
		if s.Filename == filename {
			f.sites[i] = newSite
			found = true
			break
		}
	}
	if !found {
		f.sites = append(f.sites, newSite)
	}

	return nil
}

// DeleteSite 模拟从内存中删除站点配置。
func (f *FixtureLister) DeleteSite(_ context.Context, filename string) error {
	filename = filepath.Base(filename)
	if err := validateConfigFilename(filename); err != nil {
		return err
	}

	if _, ok := f.configs[filename]; !ok {
		return ErrSiteNotFound
	}
	delete(f.configs, filename)

	var updated []Site
	for _, s := range f.sites {
		if s.Filename != filename {
			updated = append(updated, s)
		}
	}
	f.sites = updated

	return nil
}
