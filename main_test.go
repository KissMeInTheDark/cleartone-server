package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testService 使用隔离目录和回环端口，样本为不播放的定长合成字节。
func testService(t *testing.T) (*httptest.Server, string, string, string, []byte) {
	t.Helper()
	root := t.TempDir()
	data := make([]byte, 3_072_000)
	for i := range data {
		data[i] = byte(i*31 + i/120)
	}
	if err := os.WriteFile(filepath.Join(root, "样本.ct"), data, 0600); err != nil {
		t.Fatal(err)
	}
	admin, device := strings.Repeat("a", 32), strings.Repeat("d", 32)
	app, err := newApp(admin, device, root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	return server, admin, device, fmt.Sprintf("%x", sha256.Sum256(data)), data
}

// TestPrivateRoutes 保证公开资源和两种凭据边界不因运行时迁移改变。
func TestPrivateRoutes(t *testing.T) {
	server, admin, key, id, _ := testService(t)
	for _, tc := range []struct {
		path, key, body string
		code            int
	}{
		{"/", "", "", 200}, {"/index.html", "", "", 200}, {"/app.js", "", "", 200}, {"/style.css", "", "", 200}, {"/speaker.svg", "", "", 200}, {"/health", "", "", 200},
		{"/api/state", "", "", 401}, {"/api/state", key, "", 401}, {"/api/state", admin, "", 200},
		{"/api/media/" + id, admin, "", 401}, {"/api/media/foo", key, "", 404}, {"/api/sync", admin, "x=0", 401},
		{"/api/control", key, "action=stop", 401}, {"/api/control", admin, strings.Repeat("a", 4100), 413},
		{"/api/control", admin, "", 405}, {"/.env", "", "", 404}, {"/web/app.js", "", "", 404},
	} {
		method := http.MethodGet
		if tc.body != "" {
			method = http.MethodPost
		}
		req, err := http.NewRequest(method, server.URL+tc.path, strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if tc.key != "" {
			req.Header.Set("Authorization", "Bearer "+tc.key)
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != tc.code || res.Request.URL.Path != tc.path || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Content-Security-Policy") == "" {
			t.Fatalf("%s status=%d err=%v", tc.path, res.StatusCode, err)
		}
		if tc.code == 200 && len(body) == 0 {
			t.Fatalf("empty %s", tc.path)
		}
	}
	if _, err := newApp(key, key, t.TempDir(), "", false); err == nil {
		t.Fatal("duplicate credentials")
	}
	if _, err := newApp("short", key, t.TempDir(), "", false); err == nil {
		t.Fatal("invalid credentials")
	}
}

// TestResumeAfterDisconnect 30 次在包中途主动断开，只保留完整包，再从同一 ETag 续传。
func TestResumeAfterDisconnect(t *testing.T) {
	server, _, key, id, data := testService(t)
	actual := make([]byte, 0, len(data))
	tag := "\"" + id + "\""
	for i := 0; i <= 30; i++ {
		offset := len(actual)
		req, err := http.NewRequest("GET", server.URL+"/api/media/"+id, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		status := http.StatusOK
		if offset > 0 {
			status = http.StatusPartialContent
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
			req.Header.Set("If-Range", tag)
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != status || res.Header.Get("ETag") != tag || res.ContentLength != int64(len(data)-offset) {
			res.Body.Close()
			t.Fatalf("round %d, status=%d length=%d", i, res.StatusCode, res.ContentLength)
		}
		if offset > 0 && res.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", offset, len(data)-1, len(data)) {
			res.Body.Close()
			t.Fatal("wrong range")
		}
		n := 8191 + i
		if i == 30 {
			n = len(data) - offset
		}
		part := make([]byte, n)
		_, err = io.ReadFull(res.Body, part)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		actual = append(actual, part[:n-n%120]...)
	}
	if !bytes.Equal(data, actual) {
		t.Fatal("resumed media differs from source")
	}
}
