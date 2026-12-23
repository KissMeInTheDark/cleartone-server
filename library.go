package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

const mediaPacketBytes = 120

var (
	mediaID         = regexp.MustCompile("^[0-9a-f]{64}$")
	errInvalidMedia = errors.New("媒体文件或索引无效")
)

// track 只向管理端提供播放所需的元数据。
type track struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	DurationMs int    `json:"durationMs"`
}

// mediaAsset 固定索引时的文件身份，避免后续请求混入同名新文件。
type mediaAsset struct {
	path string
	info os.FileInfo
}

// catalog 发布后保持只读，旧请求在索引切换后仍可安全使用原快照。
type catalog struct {
	version string
	tracks  []track
	assets  map[string]mediaAsset
}

// library 在独立模式下只扫描一次，托管模式仅在索引变化时重载。
type library struct {
	root, index string
	snapshot    atomic.Pointer[catalog]
	reload      sync.Mutex
	seen        os.FileInfo
}

// newLibrary 检查媒体根目录。首次托管扫描未完成时提供空列表。
func newLibrary(root, index string) (*library, error) {
	if root == "" {
		return nil, errors.New("未指定媒体目录")
	}
	root = filepath.Clean(root)
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return nil, errors.New("媒体目录不存在或不是普通目录")
	}
	l := &library{root: root, index: index}
	c := &catalog{tracks: []track{}, assets: make(map[string]mediaAsset)}
	if index == "" {
		if err := c.standalone(root); err != nil {
			return nil, err
		}
	}
	l.publish(c)
	l.current()
	return l, nil
}

// publish 以有序曲目及其标题和时长生成稳定版本，文件时间戳变化不影响版本。
func (l *library) publish(c *catalog) {
	hash := sha256.New()
	for _, t := range c.tracks {
		fmt.Fprintf(hash, "%s\t%d\t%s\n", t.ID, t.DurationMs, t.Title)
	}
	c.version = hex.EncodeToString(hash.Sum(nil))
	l.snapshot.Store(c)
}

// current 只允许一个读者加载索引，其余请求立即使用上一份快照。
func (l *library) current() *catalog {
	if l.index == "" || !l.reload.TryLock() {
		return l.snapshot.Load()
	}
	defer l.reload.Unlock()
	info, err := os.Lstat(l.index)
	if err != nil || !info.Mode().IsRegular() || sameMedia(info, l.seen) {
		return l.snapshot.Load()
	}
	// 即使解析失败也记录这次尝试，防止每次轮询重复读取同一份损坏清单。
	l.seen = info
	if next, err := l.loadIndex(info); err == nil {
		l.publish(next)
	} else {
		log.Print("媒体索引无效，保留上次快照")
	}
	return l.snapshot.Load()
}

// sameMedia 同时比较身份、长度和时间，识别原子替换与普通写入。
func sameMedia(now, saved os.FileInfo) bool {
	return saved != nil && now.Mode().IsRegular() && now.Size() == saved.Size() &&
		now.ModTime().Equal(saved.ModTime()) && os.SameFile(now, saved)
}

// open 再次检查路径并核对已打开的句柄，不允许越出指定目录或读取符号链接。
func (a mediaAsset) open() (*os.File, error) {
	dir := filepath.Dir(a.path)
	if root, err := os.Lstat(dir); err != nil || !root.IsDir() {
		return nil, errInvalidMedia
	}
	now, err := os.Lstat(a.path)
	if err != nil || !sameMedia(now, a.info) {
		return nil, errInvalidMedia
	}
	f, err := os.OpenInRoot(dir, filepath.Base(a.path))
	if err != nil {
		return nil, err
	}
	if actual, err := f.Stat(); err != nil || !sameMedia(actual, a.info) {
		f.Close()
		return nil, errInvalidMedia
	}
	return f, nil
}

// inspectMedia 只接受整包，提前固定延迟获取的文件身份，防止同大小同时间替换。
func inspectMedia(path string) (mediaAsset, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < mediaPacketBytes ||
		info.Size() > math.MaxInt32 || info.Size()%mediaPacketBytes != 0 || !os.SameFile(info, info) {
		return mediaAsset{}, errInvalidMedia
	}
	return mediaAsset{path, info}, nil
}

// add 只在构建新快照期间添加元数据。每个压缩包对应 20 毫秒。
func (c *catalog) add(id, title string, asset mediaAsset) {
	c.assets[id] = asset
	c.tracks = append(c.tracks, track{id, title, int(asset.info.Size()/mediaPacketBytes) * 20})
}

// loadIndex 托管成品由扫描器计算摘要。只用合法标识拼接路径，标题仅供展示。
func (l *library) loadIndex(info os.FileInfo) (*catalog, error) {
	if root, err := os.Lstat(l.root); err != nil || !root.IsDir() {
		return nil, errInvalidMedia
	}
	f, err := (mediaAsset{l.index, info}).open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c := &catalog{tracks: []track{}, assets: make(map[string]mediaAsset)}
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		id, title, ok := strings.Cut(lines.Text(), "\t")
		if !ok || !mediaID.MatchString(id) || !utf8.ValidString(title) ||
			strings.TrimSpace(title) == "" || strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return nil, errInvalidMedia
		}
		if _, duplicate := c.assets[id]; duplicate {
			return nil, errInvalidMedia
		}
		asset, err := inspectMedia(filepath.Join(l.root, id+".ct"))
		if err != nil {
			return nil, err
		}
		c.add(id, title, asset)
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	if end, err := f.Stat(); err != nil || !sameMedia(end, info) {
		return nil, errInvalidMedia
	}
	return c, nil
}

// standalone 按文件名排序，仅索引根目录内的普通定长文件，同内容保留一条。
func (c *catalog) standalone(root string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	positions := make(map[string]int)
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".ct") {
			continue
		}
		asset, err := inspectMedia(filepath.Join(root, entry.Name()))
		if err != nil {
			return err
		}
		id, err := asset.digest()
		if err != nil {
			return err
		}
		title := strings.TrimSuffix(entry.Name(), ".ct")
		// 沿用原有排序规则，重复内容保留首次出现的位置，更新成最后一个标题。
		if pos, duplicate := positions[id]; duplicate {
			c.tracks[pos].Title = title
			c.assets[id] = asset
			continue
		}
		positions[id] = len(c.tracks)
		c.add(id, title, asset)
	}
	return nil
}

// digest 仅独立模式启动时逐文件流式计算，关闭当前文件后才处理下一首。
func (a mediaAsset) digest() (string, error) {
	f, err := a.open()
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	if end, err := f.Stat(); err != nil || !sameMedia(end, a.info) {
		return "", errInvalidMedia
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// serveMedia 只接受一个对齐到完整包起点的开放区间，续传必须携带原始强实体标签。
func (l *library) serveMedia(w http.ResponseWriter, r *http.Request, id string) {
	asset, ok := l.current().assets[id]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	size := asset.info.Size()
	tag := `"` + id + `"`
	var start int64
	status := http.StatusOK
	if ranges := r.Header.Values("Range"); len(ranges) != 0 {
		value, prefix := strings.CutPrefix(ranges[0], "bytes=")
		digits, suffix := strings.CutSuffix(value, "-")
		offset, err := strconv.ParseUint(digits, 10, 63)
		if len(ranges) != 1 || !prefix || !suffix || err != nil || int64(offset) >= size || offset%mediaPacketBytes != 0 {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if versions := r.Header.Values("If-Range"); len(versions) != 1 || versions[0] != tag {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		start, status = int64(offset), http.StatusPartialContent
	}
	f, err := asset.open()
	if err != nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	defer f.Close()
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", tag)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Length", strconv.FormatInt(size-start, 10))
	if status == http.StatusPartialContent {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, size-1, size))
	}
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	// 响应头已提交，传输中断后禁止追加文本，设备将按完整包重试。
	if _, err := io.CopyN(w, f, size-start); err != nil {
		return
	}
}
