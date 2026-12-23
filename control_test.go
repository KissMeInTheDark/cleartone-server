package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const sampleReport = "generation=0&state=idle&error=none&bufferedMs=60000&playedMs=0&retries=1&underruns=2" +
	"&mic1=32768&mic2=17&ref=3&clean=4&clips=5&wakes=6&listening=0&volume=5"

// controlFixture 用只读内存目录测试协议，不读取本机媒体。
func controlFixture(managed bool) (*control, string) {
	id := strings.Repeat("a", 64)
	lib := &library{}
	lib.publish(&catalog{
		tracks: []track{{ID: id, Title: "测试", DurationMs: 20}},
		assets: map[string]mediaAsset{id: {}},
	})
	return newControl(lib, managed), id
}

// controlRequest 模拟经过路由鉴权后的表单或快照请求。
func controlRequest(handler http.HandlerFunc, body, version string) *httptest.ResponseRecorder {
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	r := httptest.NewRequest(method, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	if version != "" {
		r.Header.Set("X-ClearTone-Catalog", version)
	}
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}

// readSnapshot 校验响应类型并解码浏览器实际收到的 JSON。
func readSnapshot(t *testing.T, w *httptest.ResponseRecorder) snapshot {
	t.Helper()
	var s snapshot
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("快照 HTTP 状态或类型不正确：%d %v", w.Code, w.Header())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestControlRevisions 验证六字段设备协议、迟到报告和两个独立修订号。
func TestControlRevisions(t *testing.T) {
	c, id := controlFixture(false)
	initial := readSnapshot(t, controlRequest(c.state, "", ""))
	g := initial.Generation
	if g <= 0 || initial.Selected != "" || initial.Playing || initial.Volume != 5 ||
		initial.Online || initial.AgeMs != -1 || initial.Device != nil || initial.Scan.State != "disabled" {
		t.Fatalf("初始状态不正确：%+v", initial)
	}
	for _, step := range []struct {
		command                                   string
		generation, play, volume, transport, gain int
		selection                                 string
	}{
		{"", 0, 0, 5, 0, 0, "-"},
		{"play&track=" + id, 1, 1, 5, 1, 0, id},
		{"pause", 1, 0, 5, 2, 0, id},
		{"volume&value=60", 1, 0, 60, 2, 1, id},
		{"resume", 1, 1, 60, 3, 1, id},
		{"play&track=" + id, 2, 1, 60, 4, 1, id},
		{"stop", 3, 0, 60, 5, 1, "-"},
		{"volume&value=0", 3, 0, 0, 5, 2, "-"},
	} {
		if step.command != "" {
			readSnapshot(t, controlRequest(c.change, "action="+step.command, ""))
		}
		want := fmt.Sprintf("%d %d %d %d %d %s", g+step.generation, step.play, step.volume,
			g+step.transport, g+step.gain, step.selection)
		got := controlRequest(c.syncDevice, sampleReport, "")
		if got.Code != 200 || got.Body.String() != want {
			t.Fatalf("%s 返回 %d %q，期望 %q", step.command, got.Code, got.Body.String(), want)
		}
	}
}

// TestCatalogHeader 目录变化后须发送新列表，即使新目录为空也不能省略。
func TestCatalogHeader(t *testing.T) {
	c, id := controlFixture(false)
	first := readSnapshot(t, controlRequest(c.state, "", ""))
	if len(first.CatalogVersion) != 64 || first.Tracks == nil || (*first.Tracks)[0].ID != id {
		t.Fatal("未返回初始目录")
	}
	for _, w := range []*httptest.ResponseRecorder{
		controlRequest(c.state, "", first.CatalogVersion),
		controlRequest(c.change, "action=play&track="+id, first.CatalogVersion),
	} {
		if readSnapshot(t, w).CatalogVersion != first.CatalogVersion || strings.Contains(w.Body.String(), `"tracks":`) {
			t.Fatal("版本匹配时仅应返回版本号")
		}
	}
	c.lib.publish(&catalog{tracks: []track{}})
	for _, w := range []*httptest.ResponseRecorder{
		controlRequest(c.state, "", first.CatalogVersion),
		controlRequest(c.change, "action=stop", first.CatalogVersion),
	} {
		s := readSnapshot(t, w)
		if !strings.Contains(w.Body.String(), `"tracks":[]`) || s.CatalogVersion == first.CatalogVersion {
			t.Fatal("旧版本未收到空目录或新版本号")
		}
	}
}

// TestReportValidation 仅有效报告刷新单调时钟和设备摘要。
func TestReportValidation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, _ := controlFixture(false)
		for _, value := range []string{"0", "1", "false", "true"} {
			body := strings.Replace(sampleReport, "listening=0", "listening="+value, 1)
			if controlRequest(c.syncDevice, body, "").Code != 200 {
				t.Fatal("设备布尔字段被拒绝")
			}
			s := readSnapshot(t, controlRequest(c.state, "", ""))
			if s.Device == nil || s.Device.Listening != (value == "1" || value == "true") ||
				s.Device.Mic1 != 32768 || s.Device.BufferedMs != 60000 || s.Device.Wakes != 6 {
				t.Fatal("实测值未正确保存")
			}
		}
		time.Sleep(5 * time.Second)
		if !readSnapshot(t, controlRequest(c.state, "", "")).Online {
			t.Fatal("恰好五秒仍应在线")
		}
		for field, bad := range map[string]string{
			"mic1": "32769", "clean": "-1", "bufferedMs": "60001", "volume": "61",
			"generation": "2147483648", "playedMs": "-1", "retries": "", "underruns": "-1",
			"listening": "2", "error": "bad/path", "state": "unknown", "wakes": "-2", "clips": "1.5",
		} {
			f, _ := url.ParseQuery(sampleReport)
			f.Set(field, bad)
			if w := controlRequest(c.syncDevice, f.Encode(), ""); w.Code != 400 || w.Body.Len() != 0 {
				t.Fatalf("无效字段 %s 未被安全拒绝", field)
			}
		}
		time.Sleep(time.Millisecond)
		s := readSnapshot(t, controlRequest(c.state, "", ""))
		if s.Online || s.AgeMs != 5001 || s.Device == nil || !s.Device.Listening {
			t.Fatal("错误上报不应刷新心跳或替换实测值")
		}
	})
}

// TestControlErrors 拒绝不明确或越界的表单，不回显错误输入。
func TestControlErrors(t *testing.T) {
	c, _ := controlFixture(false)
	for _, body := range []string{"action=play", "action=play&track=bad", "action=volume&value=61",
		"action=volume&value=-1", "action=volume", "action=stop&action=pause", "action=%ZZ", "wrong=1"} {
		if w := controlRequest(c.change, body, ""); w.Code != 400 || w.Body.Len() != 0 {
			t.Fatalf("错误命令 %q 返回 %d", body, w.Code)
		}
	}
	for _, action := range []string{"resume", "pause", "scan"} {
		if w := controlRequest(c.change, "action="+action, ""); w.Code != 409 {
			t.Fatalf("%s 应返回冲突", action)
		}
	}
	for _, code := range []int{413, 415} {
		r := httptest.NewRequest("POST", "/", strings.NewReader("action=stop"))
		w := httptest.NewRecorder()
		if code == 413 {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Body = http.MaxBytesReader(w, r.Body, 5)
		}
		c.change(w, r)
		if w.Code != code {
			t.Fatalf("期望 %d，实际 %d", code, w.Code)
		}
	}
}
