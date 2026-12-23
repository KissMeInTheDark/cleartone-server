package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// putLibraryFile 使用临时目录，按扫描器的发布方式一次替换完整文件。
func putLibraryFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path+".new", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
}

// testMediaLibrary 只使用定长测试字节，不读取机器上的媒体文件。
func testMediaLibrary(t *testing.T, data []byte) (*library, string, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "检查.ct")
	putLibraryFile(t, path, data)
	l, err := newLibrary(root, "")
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprintf("%x", sha256.Sum256(data))
	if tracks := l.current().tracks; len(tracks) != 1 || tracks[0] != (track{id, "检查", len(data) / 120 * 20}) {
		t.Fatalf("独立索引错误: %v", tracks)
	}
	return l, id, path
}

// TestLibraryIndex 校验冷启动、同名替换、损坏隔离、空清单及快照版本。
func TestLibraryIndex(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "tracks")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dir, "library.tsv")
	l, err := newLibrary(root, index)
	if err != nil {
		t.Fatal(err)
	}
	empty := l.current()
	if empty.tracks == nil || len(empty.assets) != 0 || !mediaID.MatchString(empty.version) {
		t.Fatal("首次扫描之前必须提供带版本的空列表")
	}
	data := make([]byte, 360)
	id := fmt.Sprintf("%x", sha256.Sum256(data))
	row := id + "\t故事集/第一章\n"
	putLibraryFile(t, index, []byte(row))
	if l.current() != empty {
		t.Fatal("不应加载文件尚未就绪的清单")
	}
	putLibraryFile(t, filepath.Join(root, id+".ct"), data)
	if l.current() != empty {
		t.Fatal("未更新的损坏清单不应重复加载")
	}
	putLibraryFile(t, index, []byte(row))
	first := l.current()
	if len(first.tracks) != 1 || first.tracks[0] != (track{id, "故事集/第一章", 60}) ||
		first.version == empty.version || first != l.current() {
		t.Fatal("有效快照没有发布或复用")
	}
	for _, bad := range []string{"../bad\t名称\n", row + row, row + "partial", id + "\t   \n", id + "\t多\t列\n", id + "\t\xff\n"} {
		putLibraryFile(t, index, []byte(bad))
		if l.current() != first {
			t.Fatal("坏索引替换了上次有效快照")
		}
	}
	// 索引受损时已经播放的客户端仍应能按旧标识继续读取。
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Range", "bytes=120-")
	req.Header.Set("If-Range", strconv.Quote(id))
	result := httptest.NewRecorder()
	l.serveMedia(result, req, id)
	if result.Code != 206 || !bytes.Equal(result.Body.Bytes(), data[120:]) {
		t.Fatal("坏索引中断了仍有效的续传")
	}
	if err := os.Remove(index); err != nil {
		t.Fatal(err)
	}
	if l.current() != first {
		t.Fatal("索引丢失时应保留上次有效快照")
	}
	putLibraryFile(t, index, []byte(row))
	if l.current().version != first.version {
		t.Fatal("同内容重复发布不应改变版本")
	}
	stamp := l.seen.ModTime()
	putLibraryFile(t, index, []byte(id+"\t故事集/第二章\n"))
	if err := os.Chtimes(index, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if second := l.current(); second.version == first.version || first.tracks[0].Title != "故事集/第一章" {
		t.Fatal("未识别同大小同时间的文件替换，或旧快照遭到修改")
	}
	putLibraryFile(t, index, nil)
	if c := l.current(); c.version != empty.version || c.tracks == nil || len(c.tracks) != 0 {
		t.Fatal("完整空索引应替换旧列表")
	}
}

// TestLibraryParallelReaders 模拟刷新中的并发控制与媒体请求，应复用上一份完整快照。
func TestLibraryParallelReaders(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "library.tsv")
	l, err := newLibrary(root, index)
	if err != nil {
		t.Fatal(err)
	}
	old := l.current()
	l.reload.Lock()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if l.current() != old {
				t.Error("并发读取返回了未完成的快照")
			}
		})
	}
	wg.Wait()
	l.reload.Unlock()
}

// TestLibraryResponses 检查完整内容、开放区间、重复请求头和版本约束。
func TestLibraryResponses(t *testing.T) {
	data := make([]byte, 480)
	for i := range data {
		data[i] = byte(i)
	}
	l, id, _ := testMediaLibrary(t, data)
	tag := strconv.Quote(id)
	for _, tc := range []struct {
		ranges, tags  []string
		status, start int
	}{
		{nil, nil, 200, 0},
		{[]string{"bytes=0-"}, []string{tag}, 206, 0},
		{[]string{"bytes=120-"}, []string{tag}, 206, 120},
		{[]string{"bytes=360-"}, []string{tag}, 206, 360},
		{[]string{"bytes=120-"}, nil, 412, 0},
		{[]string{"bytes=120-"}, []string{id}, 412, 0},
		{[]string{"bytes=120-"}, []string{"W/" + tag}, 412, 0},
		{[]string{"bytes=120-"}, []string{tag, tag}, 412, 0},
		{[]string{"bytes=120-", "bytes=240-"}, []string{tag}, 416, 0},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header["Range"] = tc.ranges
		req.Header["If-Range"] = tc.tags
		res := httptest.NewRecorder()
		l.serveMedia(res, req, id)
		if res.Code != tc.status {
			t.Fatalf("区间 %q 得到 %d，应为 %d", tc.ranges, res.Code, tc.status)
		}
		if tc.status < 300 {
			if !bytes.Equal(res.Body.Bytes(), data[tc.start:]) || res.Header().Get("ETag") != tag ||
				res.Header().Get("Content-Length") != strconv.Itoa(len(data)-tc.start) ||
				res.Header().Get("Accept-Ranges") != "bytes" || res.Header().Get("Content-Type") != "application/octet-stream" {
				t.Fatalf("响应内容错误，区间 %q", tc.ranges)
			}
			want := ""
			if tc.status == 206 {
				want = fmt.Sprintf("bytes %d-479/480", tc.start)
			}
			if res.Header().Get("Content-Range") != want {
				t.Fatal("区间响应头错误")
			}
		}
	}
	for _, value := range []string{"", "bytes=1-", "bytes=480-", "bytes=-5", "bytes=0-3,5-", "bytes=0-119",
		"Bytes=120-", "bytes=+120-", "bytes= 120-", "bytes=120--", "bytes=" + strings.Repeat("9", 32) + "-"} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Range", value)
		res := httptest.NewRecorder()
		l.serveMedia(res, req, id)
		if res.Code != 416 || res.Header().Get("Content-Range") != "bytes */480" || res.Body.Len() != 0 {
			t.Fatalf("非法区间 %q 未返回 416", value)
		}
	}
	res := httptest.NewRecorder()
	l.serveMedia(res, httptest.NewRequest("HEAD", "/", nil), id)
	if res.Code != 200 || res.Header().Get("Content-Length") != "480" || res.Body.Len() != 0 {
		t.Fatal("HEAD 不应写入响应体")
	}
	res = httptest.NewRecorder()
	l.serveMedia(res, httptest.NewRequest("GET", "/", nil), "../unknown")
	if res.Code != 404 {
		t.Fatal("不允许任意路径")
	}
}

// TestLibraryChangedMedia 同长度、同时间戳也必须通过文件身份识别替换。
func TestLibraryChangedMedia(t *testing.T) {
	l, id, path := testMediaLibrary(t, make([]byte, 240))
	stamp := l.current().assets[id].info.ModTime()
	putLibraryFile(t, path, bytes.Repeat([]byte{1}, 240))
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	res := httptest.NewRecorder()
	l.serveMedia(res, httptest.NewRequest("GET", "/", nil), id)
	if res.Code != 409 || res.Body.Len() != 0 {
		t.Fatal("文件替换后仍提供旧标识")
	}
	putLibraryFile(t, path, []byte{1})
	if _, err := newLibrary(filepath.Dir(path), ""); err == nil {
		t.Fatal("独立索引不允许半包")
	}
}

// TestLibrarySymlinks 不通过扫描器索引或普通文件别名读取符号链接。
func TestLibrarySymlinks(t *testing.T) {
	l, id, path := testMediaLibrary(t, make([]byte, 120))
	moved := path + ".source"
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, path); err != nil {
		t.Skip("系统不允许创建测试符号链接")
	}
	res := httptest.NewRecorder()
	l.serveMedia(res, httptest.NewRequest("GET", "/", nil), id)
	if res.Code != 409 {
		t.Fatal("拒绝读取被替换为链接的文件")
	}
	root := filepath.Dir(path)
	index := filepath.Join(root, "library.tsv")
	if err := os.Symlink(moved, filepath.Join(root, id+".ct")); err != nil {
		t.Fatal(err)
	}
	putLibraryFile(t, index, []byte(id+"\t链接\n"))
	lib, err := newLibrary(root, index)
	if err != nil || len(lib.current().tracks) != 0 {
		t.Fatal("托管索引不能指向链接")
	}
}

// TestStandaloneDuplicate 与既有独立目录行为一致，同一内容保留排序后的最后一个标题。
func TestStandaloneDuplicate(t *testing.T) {
	root := t.TempDir()
	putLibraryFile(t, filepath.Join(root, "a.ct"), make([]byte, 120))
	putLibraryFile(t, filepath.Join(root, "b.ct"), make([]byte, 240))
	putLibraryFile(t, filepath.Join(root, "c.ct"), make([]byte, 120))
	l, err := newLibrary(root, "")
	if err != nil {
		t.Fatal(err)
	}
	tracks := l.current().tracks
	if len(tracks) != 2 || tracks[0].Title != "c" || tracks[1].Title != "b" {
		t.Fatal("重复文件应保留首次位置，最后标题")
	}
}
