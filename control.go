package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// device 只保存最近一次有效的设备摘要，不接收音频。
type device struct {
	Generation int    `json:"generation"`
	State      string `json:"state"`
	Error      string `json:"error"`
	BufferedMs int    `json:"bufferedMs"`
	PlayedMs   int    `json:"playedMs"`
	Retries    int    `json:"retries"`
	Underruns  int    `json:"underruns"`
	Mic1       int    `json:"mic1"`
	Mic2       int    `json:"mic2"`
	Ref        int    `json:"ref"`
	Clean      int    `json:"clean"`
	Clips      int    `json:"clips"`
	Wakes      int    `json:"wakes"`
	Listening  bool   `json:"listening"`
	Volume     int    `json:"volume"`
}

// target 的两个修订号只发给音箱，避免重复轮询撤销本地按键操作。
type target struct {
	Selected          string `json:"selected"`
	Playing           bool   `json:"playing"`
	Volume            int    `json:"volume"`
	Generation        int    `json:"generation"`
	transportRevision int
	volumeRevision    int
}

// snapshot 区分未变化的曲库（省略 tracks）和新版本的空曲库（返回 []）。
type snapshot struct {
	target
	CatalogVersion string     `json:"catalogVersion"`
	Tracks         *[]track   `json:"tracks,omitempty"`
	Online         bool       `json:"online"`
	AgeMs          int64      `json:"ageMs"`
	Device         *device    `json:"device"`
	Scan           scanStatus `json:"scan"`
}

// control 只在锁内读写单音箱的目标、最新心跳和扫描状态。
type control struct {
	lib      *library
	runScan  func() scanStatus
	mu       sync.Mutex
	target   target
	changed  chan struct{}
	report   *device
	received time.Time
	scan     scanStatus
}

// newControl 每次启动重新生成代号并保持停止，收到点播命令后才播放。
func newControl(lib *library, managed bool) *control {
	generation := 1 + rand.IntN(999_999_999)
	c := &control{
		lib:    lib,
		target: target{Volume: 5, Generation: generation, transportRevision: generation, volumeRevision: generation},
		scan:   scanStatus{State: "disabled"},
	}
	if managed {
		c.runScan = executeScan
		c.scan.State = "pending"
	}
	return c
}

// state 只读管理快照，不改变任何目标。
func (c *control) state(w http.ResponseWriter, r *http.Request) {
	c.respond(w, r, nil)
}

// respond 在同一临界区内应用命令并取出快照。索引读取和响应编码都不持有控制锁。
func (c *control) respond(w http.ResponseWriter, r *http.Request, command url.Values) {
	var cat *catalog
	if command.Get("action") == "play" {
		cat = c.lib.current()
		if _, exists := cat.assets[command.Get("track")]; !exists {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	c.mu.Lock()
	if command != nil {
		if code := c.target.apply(command); code != http.StatusOK {
			c.mu.Unlock()
			w.WriteHeader(code)
			return
		}
		// 同一目标的等待者共享通知，只有成功修改修订号才广播。
		if c.changed != nil {
			close(c.changed)
			c.changed = nil
		}
	}
	s := snapshot{target: c.target, Device: c.report, AgeMs: -1, Scan: c.scan}
	if s.Device != nil {
		s.AgeMs = time.Since(c.received).Milliseconds()
		s.Online = s.AgeMs >= 0 && s.AgeMs <= 5000
	}
	c.mu.Unlock()

	if cat == nil {
		cat = c.lib.current()
	}
	s.CatalogVersion = cat.version
	if versions := r.Header.Values("X-ClearTone-Catalog"); len(versions) != 1 || versions[0] != cat.version {
		s.Tracks = &cat.tracks
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s)
}

// readForm 只读取 POST 表单，防止 URL 参数替代正文或重复字段改变命令含义。
func readForm(w http.ResponseWriter, r *http.Request) url.Values {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/x-www-form-urlencoded" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return nil
	}
	if err := r.ParseForm(); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
		} else {
			w.WriteHeader(http.StatusBadRequest)
		}
		return nil
	}
	for _, values := range r.PostForm {
		if len(values) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return nil
		}
	}
	return r.PostForm
}

// change 先完成参数和曲目检查，再更新目标。扫描不改变播放状态。
func (c *control) change(w http.ResponseWriter, r *http.Request) {
	form := readForm(w, r)
	if form == nil {
		return
	}
	if form.Get("action") == "scan" {
		if c.runScan == nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		c.startScan()
		c.state(w, r)
		return
	}
	c.respond(w, r, form)
}

// nextRevision 固件只接受正的有符号 32 位修订号。
func nextRevision(n int) int {
	return n%math.MaxInt32 + 1
}

// apply 切歌和停止改变播放代号，暂停与音量保留音频游标。
func (t *target) apply(form url.Values) int {
	action := form.Get("action")
	switch action {
	case "play", "stop":
		t.Playing = action == "play"
		t.Selected = ""
		if t.Playing {
			t.Selected = form.Get("track")
		}
		t.Generation = nextRevision(t.Generation)
		t.transportRevision = nextRevision(t.transportRevision)
	case "pause", "resume":
		if t.Selected == "" {
			return http.StatusConflict
		}
		t.Playing = action == "resume"
		t.transportRevision = nextRevision(t.transportRevision)
	case "volume":
		value, err := strconv.ParseUint(form.Get("value"), 10, 31)
		if err != nil || value > 60 {
			return http.StatusBadRequest
		}
		t.Volume = int(value)
		t.volumeRevision = nextRevision(t.volumeRevision)
	default:
		return http.StatusBadRequest
	}
	return http.StatusOK
}

var deviceError = regexp.MustCompile(`^[a-z0-9_]{1,48}$`)

// parseDevice 所有字段必填，沿用固件的整数范围与布尔值表示。
func parseDevice(form url.Values) *device {
	d := &device{State: form.Get("state"), Error: form.Get("error")}
	if len(form) != 15 || !deviceError.MatchString(d.Error) {
		return nil
	}
	switch d.State {
	case "idle", "buffering", "playing", "paused", "ended", "error":
	default:
		return nil
	}
	switch strings.ToLower(form.Get("listening")) {
	case "true", "1", "on", "yes":
		d.Listening = true
	case "false", "0", "off", "no":
	default:
		return nil
	}
	for _, field := range []struct {
		name string
		dest *int
		max  uint64
	}{
		{"generation", &d.Generation, math.MaxInt32},
		{"bufferedMs", &d.BufferedMs, 60000},
		{"playedMs", &d.PlayedMs, math.MaxInt32},
		{"retries", &d.Retries, math.MaxInt32},
		{"underruns", &d.Underruns, math.MaxInt32},
		{"mic1", &d.Mic1, 32768}, {"mic2", &d.Mic2, 32768},
		{"ref", &d.Ref, 32768}, {"clean", &d.Clean, 32768},
		{"clips", &d.Clips, math.MaxInt32}, {"wakes", &d.Wakes, math.MaxInt32},
		{"volume", &d.Volume, 60},
	} {
		n, err := strconv.ParseUint(form.Get(field.name), 10, 31)
		if err != nil || n > field.max {
			return nil
		}
		*field.dest = int(n)
	}
	return d
}

// syncDevice 迟到的心跳只更新实测值，响应始终使用目标，六个 ASCII 字段后没有换行。
func (c *control) syncDevice(w http.ResponseWriter, r *http.Request) {
	form := readForm(w, r)
	if form == nil {
		return
	}
	d := parseDevice(form)
	if d == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	wait := r.Header.Values("X-ClearTone-Wait")
	c.mu.Lock()
	c.report, c.received = d, time.Now()
	t := c.target
	// 版本比较和订阅与目标修改共用一把锁，避免漏掉刚到的命令。
	if len(wait) == 1 && wait[0] == fmt.Sprintf("%d %d %d", t.Generation, t.transportRevision, t.volumeRevision) {
		if c.changed == nil {
			c.changed = make(chan struct{})
		}
		changed := c.changed
		c.mu.Unlock()
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		case <-time.After(500 * time.Millisecond):
		}
		c.mu.Lock()
		t = c.target
	}
	c.mu.Unlock()
	play, id := 0, t.Selected
	if t.Playing {
		play = 1
	}
	if id == "" {
		id = "-"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "%d %d %d %d %d %s", t.Generation, play, t.Volume, t.transportRevision, t.volumeRevision, id)
}
