package docker

import (
	"context"
	"strings"
	"time"
)

// FixtureLister 提供静态的模拟 Docker 容器数据，供本地开发和测试使用。
type FixtureLister struct {
	containers []Container
	details    map[string]ContainerDetail
	logs       map[string]string
}

// NewFixtureLister 创建一个带有预设数据的 FixtureLister。
func NewFixtureLister() *FixtureLister {
	now := time.Now()
	
	cList := []Container{
		{
			ID:        "d621516e8ab1f81d11f81d11f81d11f81d11f81d11f81d11f81d11f81d11f812",
			Names:     []string{"api-gateway"},
			Image:     "nginx:alpine",
			State:     "running",
			Status:    "Up 2 hours (healthy)",
			IPAddress: "172.18.0.2",
			Created:   now.Add(-2 * time.Hour).Unix(),
			Ports: []Port{
				{IP: "0.0.0.0", PrivatePort: 80, PublicPort: 80, Type: "tcp"},
				{IP: "0.0.0.0", PrivatePort: 443, PublicPort: 443, Type: "tcp"},
			},
		},
		{
			ID:        "a56b46ef67e2a9b233a1023a1023a1023a1023a1023a1023a1023a1023a1023b",
			Names:     []string{"redis-cache"},
			Image:     "redis:7-alpine",
			State:     "running",
			Status:    "Up 5 days",
			IPAddress: "172.18.0.3",
			Created:   now.Add(-5 * 24 * time.Hour).Unix(),
			Ports: []Port{
				{IP: "127.0.0.1", PrivatePort: 6379, PublicPort: 6379, Type: "tcp"},
			},
		},
		{
			ID:        "f81d11f81d11f81d11f81d11f81d11f81d11f81d11f81d11f81d11f81d11f81c",
			Names:     []string{"postgres-db"},
			Image:     "postgres:15-alpine",
			State:     "running",
			Status:    "Up 12 days",
			IPAddress: "172.18.0.4",
			Created:   now.Add(-12 * 24 * time.Hour).Unix(),
			Ports: []Port{
				{IP: "0.0.0.0", PrivatePort: 5432, PublicPort: 5432, Type: "tcp"},
			},
		},
		{
			ID:        "bc2e987c65d4e321a098bc2e987c65d4e321a098bc2e987c65d4e321a098bc2d",
			Names:     []string{"web-app"},
			Image:     "node:18-alpine",
			State:     "running",
			Status:    "Up 3 hours",
			IPAddress: "172.18.0.5",
			Created:   now.Add(-3 * time.Hour).Unix(),
			Ports: []Port{
				{IP: "0.0.0.0", PrivatePort: 3000, PublicPort: 3000, Type: "tcp"},
			},
		},
		{
			ID:        "ee567aaabbbccc000111222333444555666777888999aaabbbcccdddeeefff00",
			Names:     []string{"backup-cron"},
			Image:     "alpine:latest",
			State:     "exited",
			Status:    "Exited (0) 5 hours ago",
			IPAddress: "",
			Created:   now.Add(-6 * time.Hour).Unix(),
			Ports:     []Port{},
		},
		{
			ID:        "ff9876543210abcdef0123456789ff9876543210abcdef0123456789ff9876",
			Names:     []string{"broken-service"},
			Image:     "python:3.9-slim",
			State:     "exited",
			Status:    "Exited (137) 10 minutes ago",
			IPAddress: "",
			Created:   now.Add(-1 * time.Hour).Unix(),
			Ports:     []Port{},
		},
	}

	details := make(map[string]ContainerDetail)
	logs := make(map[string]string)

	// 初始化 api-gateway
	details[cList[0].ID] = ContainerDetail{
		Container:    cList[0],
		Command:      "nginx -g 'daemon off;'",
		StartedAt:    now.Add(-2 * time.Hour).Format(time.RFC3339),
		FinishedAt:   "0001-01-01T00:00:00Z",
		RestartCount: 2,
		OOMKilled:    false,
		Mounts: []Mount{
			{Source: "/etc/serverlite/nginx/nginx.conf", Destination: "/etc/nginx/nginx.conf", Mode: "ro"},
			{Source: "/var/www/html", Destination: "/usr/share/nginx/html", Mode: "rw"},
		},
		Env: []string{
			"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			"NGINX_VERSION=1.25.1",
		},
	}
	logs[cList[0].ID] = strings.TrimSpace(`
2026/05-26 21:00:00 [info] 1#1: Using 127.0.0.1 for resolver.
2026/05-26 21:00:00 [notice] 1#1: using the "epoll" event method
2026/05-26 21:00:00 [notice] 1#1: nginx/1.25.1
2026/05-26 21:00:00 [notice] 1#1: start worker process 31
2026/05-26 21:00:00 [notice] 1#1: start worker process 32
172.18.0.1 - - [26/May/2026:21:05:12 +0000] "GET /health HTTP/1.1" 200 23 "-" "ServerLite-Monitor/1.0"
172.18.0.1 - - [26/May/2026:21:10:12 +0000] "GET /health HTTP/1.1" 200 23 "-" "ServerLite-Monitor/1.0"
172.18.0.1 - - [26/May/2026:21:15:12 +0000] "GET /health HTTP/1.1" 200 23 "-" "ServerLite-Monitor/1.0"
172.18.0.1 - - [26/May/2026:21:20:12 +0000] "GET /health HTTP/1.1" 200 23 "-" "ServerLite-Monitor/1.0"
`)

	// 初始化 redis-cache
	details[cList[1].ID] = ContainerDetail{
		Container:    cList[1],
		Command:      "docker-entrypoint.sh redis-server --appendonly yes",
		StartedAt:    now.Add(-5 * 24 * time.Hour).Format(time.RFC3339),
		FinishedAt:   "0001-01-01T00:00:00Z",
		RestartCount: 0,
		OOMKilled:    false,
		Mounts: []Mount{
			{Source: "/var/lib/serverlite/redis/data", Destination: "/data", Mode: "rw"},
		},
		Env: []string{
			"REDIS_VERSION=7.2.1",
		},
	}
	logs[cList[1].ID] = strings.TrimSpace(`
1:C 21 May 2026 23:00:00.123 # oO0OoO0OoO0Oo Redis is starting oO0OoO0OoO0Oo
1:C 21 May 2026 23:00:00.124 # Redis version=7.2.1, bits=64, commit=00000000, modified=0, pid=1, just started
1:M 21 May 2026 23:00:00.125 * Running mode=standalone, port=6379.
1:M 21 May 2026 23:00:00.125 # Server initialized
1:M 21 May 2026 23:00:00.126 * Loading RDB produced by version 7.2.1
1:M 21 May 2026 23:00:00.130 * RDB age 12 seconds
1:M 21 May 2026 23:00:00.130 * RDB image file is OK, loading succeeded.
1:M 21 May 2026 23:00:00.131 * Ready to accept connections tcp
`)

	// 初始化 postgres-db
	details[cList[2].ID] = ContainerDetail{
		Container:    cList[2],
		Command:      "docker-entrypoint.sh postgres",
		StartedAt:    now.Add(-12 * 24 * time.Hour).Format(time.RFC3339),
		FinishedAt:   "0001-01-01T00:00:00Z",
		RestartCount: 0,
		OOMKilled:    false,
		Mounts: []Mount{
			{Source: "/var/lib/serverlite/postgres/data", Destination: "/var/lib/postgresql/data", Mode: "rw"},
		},
		Env: []string{
			"POSTGRES_DB=serverlite",
			"POSTGRES_USER=postgres",
			"POSTGRES_PASSWORD=********",
		},
	}
	logs[cList[2].ID] = strings.TrimSpace(`
PostgreSQL Database directory appears to contain a database; Skipping initialization
server started
2026-05-14 23:00:00.123 UTC [1] LOG:  starting PostgreSQL 15.3 on x86_64-pc-linux-musl, compiled by gcc (Alpine 12.2.1_git20220924-r10) 12.2.1 20220924, 64-bit
2026-05-14 23:00:00.124 UTC [1] LOG:  listening on IPv4 address "0.0.0.0", port 5432
2026-05-14 23:00:00.124 UTC [1] LOG:  listening on IPv6 address "::", port 5432
2026-05-14 23:00:00.125 UTC [1] LOG:  listening on Unix socket "/var/run/postgresql/.s.PGSQL.5432"
2026-05-14 23:00:00.130 UTC [24] LOG:  database system was shut down at 2026-05-14 22:58:12 UTC
2026-05-14 23:00:00.131 UTC [1] LOG:  database system is ready to accept connections
`)

	// 初始化 web-app
	details[cList[3].ID] = ContainerDetail{
		Container:    cList[3],
		Command:      "docker-entrypoint.sh npm run start",
		StartedAt:    now.Add(-3 * time.Hour).Format(time.RFC3339),
		FinishedAt:   "0001-01-01T00:00:00Z",
		RestartCount: 1,
		OOMKilled:    false,
		Mounts: []Mount{
			{Source: "/var/www/apps/web-app", Destination: "/app", Mode: "rw"},
		},
		Env: []string{
			"NODE_ENV=production",
			"PORT=3000",
		},
	}
	logs[cList[3].ID] = strings.TrimSpace(`
> web-app@0.1.0 start
> node dist/main.js

[Nest] 1  - 05/26/2026, 8:00:00 PM     LOG [NestFactory] Starting Nest application...
[Nest] 1  - 05/26/2026, 8:00:00 PM     LOG [InstanceLoader] AppModule dependencies initialized +10ms
[Nest] 1  - 05/26/2026, 8:00:00 PM     LOG [InstanceLoader] DatabaseModule dependencies initialized +1ms
[Nest] 1  - 05/26/2026, 8:00:00 PM     LOG [RoutesResolver] UsersController {/api/v1/users}: +20ms
[Nest] 1  - 05/26/2026, 8:00:00 PM     LOG [RouterExplorer] Mapped {/api/v1/users, GET} route +2ms
[Nest] 1  - 05/26/2026, 8:00:00 PM     LOG [RouterExplorer] Mapped {/api/v1/users, POST} route +1ms
[Nest] 1  - 05/26/2026, 8:00:00 PM     LOG [NestApplication] Nest application successfully started +5ms
Nest app listening on port 3000.
`)

	// 初始化 backup-cron
	details[cList[4].ID] = ContainerDetail{
		Container:    cList[4],
		Command:      "sh -c 'tar -czf /backup/db.tar.gz /data && echo \"Backup finished!\"'",
		StartedAt:    now.Add(-6 * time.Hour).Format(time.RFC3339),
		FinishedAt:   now.Add(-5 * time.Hour - 58 * time.Minute).Format(time.RFC3339),
		RestartCount: 0,
		OOMKilled:    false,
		Mounts: []Mount{
			{Source: "/var/lib/serverlite/backups", Destination: "/backup", Mode: "rw"},
			{Source: "/var/lib/serverlite/postgres/data", Destination: "/data", Mode: "ro"},
		},
		Env: []string{
			"BACKUP_NAME=daily-backup",
		},
	}
	logs[cList[4].ID] = strings.TrimSpace(`
tar: removing leading '/' from member names
Backup finished!
`)

	// 初始化 broken-service
	details[cList[5].ID] = ContainerDetail{
		Container:    cList[5],
		Command:      "python manage.py runserver",
		StartedAt:    now.Add(-1 * time.Hour).Format(time.RFC3339),
		FinishedAt:   now.Add(-10 * time.Minute).Format(time.RFC3339),
		RestartCount: 5,
		OOMKilled:    true,
		Mounts:       []Mount{},
		Env: []string{
			"PYTHONUNBUFFERED=1",
		},
	}
	logs[cList[5].ID] = strings.TrimSpace(`
System check identified no issues (0 silenced).
May 26, 2026 - 22:00:00
Django version 4.2, using settings 'app.settings'
Starting development server at http://0.0.0.0:8000/
Quit the server with CONTROL-C.
Memory limit exceeded. OOM Killer terminating process.
Killed
`)

	return &FixtureLister{
		containers: cList,
		details:    details,
		logs:       logs,
	}
}

// ListContainers 列出所有模拟容器。
func (f *FixtureLister) ListContainers(ctx context.Context) ([]Container, error) {
	return f.containers, nil
}

// GetContainer 获取模拟容器详情。
func (f *FixtureLister) GetContainer(ctx context.Context, id string) (ContainerDetail, error) {
	detail, ok := f.details[id]
	if !ok {
		return ContainerDetail{}, ErrContainerNotFound
	}
	return detail, nil
}

// GetContainerLogs 获取模拟容器日志。
func (f *FixtureLister) GetContainerLogs(ctx context.Context, id string, limit int) (string, error) {
	logContent, ok := f.logs[id]
	if !ok {
		return "", ErrContainerNotFound
	}
	
	lines := strings.Split(logContent, "\n")
	if limit > 0 && len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return strings.Join(lines, "\n"), nil
}

// StartContainer 模拟启动容器。
func (f *FixtureLister) StartContainer(ctx context.Context, id string) error {
	detail, ok := f.details[id]
	if !ok {
		return ErrContainerNotFound
	}
	detail.State = "running"
	detail.Status = "Up 1 second"
	detail.Container.State = "running"
	detail.Container.Status = "Up 1 second"
	f.details[id] = detail

	for i, c := range f.containers {
		if c.ID == id {
			f.containers[i] = detail.Container
			break
		}
	}
	return nil
}

// StopContainer 模拟停止容器。
func (f *FixtureLister) StopContainer(ctx context.Context, id string) error {
	detail, ok := f.details[id]
	if !ok {
		return ErrContainerNotFound
	}
	detail.State = "exited"
	detail.Status = "Exited (0) 1 second ago"
	detail.Container.State = "exited"
	detail.Container.Status = "Exited (0) 1 second ago"
	f.details[id] = detail

	for i, c := range f.containers {
		if c.ID == id {
			f.containers[i] = detail.Container
			break
		}
	}
	return nil
}

// RestartContainer 模拟重启容器。
func (f *FixtureLister) RestartContainer(ctx context.Context, id string) error {
	detail, ok := f.details[id]
	if !ok {
		return ErrContainerNotFound
	}
	detail.State = "running"
	detail.Status = "Up 1 second"
	detail.Container.State = "running"
	detail.Container.Status = "Up 1 second"
	detail.RestartCount++
	f.details[id] = detail

	for i, c := range f.containers {
		if c.ID == id {
			f.containers[i] = detail.Container
			break
		}
	}
	return nil
}

// DeleteContainer 模拟删除容器。
func (f *FixtureLister) DeleteContainer(ctx context.Context, id string) error {
	_, ok := f.details[id]
	if !ok {
		return ErrContainerNotFound
	}
	delete(f.details, id)
	delete(f.logs, id)

	var updated []Container
	for _, c := range f.containers {
		if c.ID != id {
			updated = append(updated, c)
		}
	}
	f.containers = updated
	return nil
}
