// ClearTone 单设备服务。发布二进制内置管理页，不依赖工作目录中的 Web 文件。
package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed VERSION
var version string

// 只允许打包管理页实际使用的文件，避免把本地测试数据带入可执行文件。
//
//go:embed web/index.html web/app.js web/style.css web/speaker.svg
var site embed.FS

var (
	keyFormat  = regexp.MustCompile(`^[A-Za-z0-9_-]{32,96}$`)
	mediaRoute = regexp.MustCompile(`^/api/media/[0-9a-f]{64}$`)
)

// app 保存独立的两种身份，认证发生在读取表单、目录及媒体之前。
type app struct {
	admin, device string
	library       *library
	control       *control
}

// newApp 检查凭据，禁止管理员和设备复用密钥。
func newApp(admin, device, media, index string, managed bool) (*app, error) {
	if !keyFormat.MatchString(admin) || !keyFormat.MatchString(device) || admin == device {
		return nil, errors.New("set distinct CT_ADMIN_KEY and CT_DEVICE_KEY (32-96 URL-safe characters)")
	}
	lib, err := newLibrary(media, index)
	if err != nil {
		return nil, errors.New("cannot open media library, check CT_MEDIA and CT_INDEX")
	}
	return &app{"Bearer " + admin, "Bearer " + device, lib, newControl(lib, managed)}, nil
}

// ServeHTTP 采用精确匹配，禁止路径修正、未授权的文件枚举与目录跳转。
func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	path := r.URL.EscapedPath()
	var key string
	method := http.MethodGet
	switch path {
	case "/", "/index.html", "/app.js", "/style.css", "/speaker.svg", "/health":
	case "/api/state":
		key = a.admin
	case "/api/control":
		method, key = http.MethodPost, a.admin
	case "/api/sync":
		method, key = http.MethodPost, a.device
	default:
		if !mediaRoute.MatchString(path) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		key = a.device
	}
	if key != "" {
		auth := r.Header.Values("Authorization")
		if len(auth) != 1 || subtle.ConstantTimeCompare([]byte(auth[0]), []byte(key)) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	}
	if r.Method != method && !(method == http.MethodGet && r.Method == http.MethodHead) {
		h.Set("Allow", method)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if method == http.MethodPost {
		const limit = 4096
		if r.ContentLength > limit {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
	}
	switch path {
	case "/health":
		h.Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	case "/api/state":
		a.control.state(w, r)
	case "/api/control":
		a.control.change(w, r)
	case "/api/sync":
		a.control.syncDevice(w, r)
	default:
		if id, ok := strings.CutPrefix(path, "/api/media/"); ok {
			a.library.serveMedia(w, r, id)
			return
		}
		if path == "/" {
			path = "/index.html"
		}
		// 显式响应首页，避免 /index.html 触发标准文件服务的重定向。
		if path == "/index.html" {
			data, _ := site.ReadFile("web/index.html")
			h.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
		http.ServeFileFS(w, r, site, "web"+path)
	}
}

// env 使用非空配置，独立进程默认仅监听本机。
func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// run 仅在套接字可用后启动扫描，避免端口冲突时更改数据卷。
func run(ctx context.Context) error {
	port, err := strconv.ParseUint(env("CT_PORT", "8080"), 10, 16)
	if err != nil {
		return errors.New("invalid CT_PORT")
	}
	managed := os.Getenv("CT_MANAGED") == "1"
	a, err := newApp(os.Getenv("CT_ADMIN_KEY"), os.Getenv("CT_DEVICE_KEY"), env("CT_MEDIA", "media"), os.Getenv("CT_INDEX"), managed)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(env("CT_BIND", "127.0.0.1"), strconv.Itoa(int(port))))
	if err != nil {
		return errors.New("cannot listen, check CT_BIND and CT_PORT")
	}
	defer listener.Close()
	// 媒体连接可持续数小时。限制请求读取和空闲时长，不设置截断整首音频的总写入时限。
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192}
	if managed {
		a.control.startScan()
	}
	log.Printf("ClearTone %s listening on port %d", strings.TrimSpace(version), listener.Addr().(*net.TCPAddr).Port)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(stop); err != nil {
			return srv.Close()
		}
		return nil
	}
}

// main 不从命令行接收凭据，也不向启动日志输出密钥或媒体路径。
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(strings.TrimSpace(version))
		return
	}
	if len(os.Args) != 1 {
		log.Fatal("usage: cleartone [--version]")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}
