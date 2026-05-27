package webui

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed dist/*
var dist embed.FS

// Handler 返回嵌入式前端 SPA 的 HTTP handler。
func Handler() (http.Handler, error) {
	subFS, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, fmt.Errorf("open embedded web ui: %w", err)
	}
	return &spaHandler{
		files:      subFS,
		fileServer: http.FileServer(http.FS(subFS)),
	}, nil
}

type spaHandler struct {
	files      fs.FS
	fileServer http.Handler
}

func (h *spaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if cleanPath == "." || cleanPath == "" {
		cleanPath = "index.html"
	}

	file, err := h.files.Open(cleanPath)
	if err == nil {
		_ = file.Close() // 只探测文件存在性，关闭失败不影响响应。
		h.fileServer.ServeHTTP(w, r)
		return
	}
	if !errors.Is(err, fs.ErrNotExist) {
		http.Error(w, "failed to read embedded asset", http.StatusInternalServerError)
		return
	}
	if ext := path.Ext(cleanPath); ext != "" {
		http.NotFound(w, r)
		return
	}

	next := r.Clone(r.Context())
	next.URL.Path = "/"
	h.fileServer.ServeHTTP(w, next)
}
