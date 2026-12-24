package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// syncWithWait 模拟设备用上一次响应的修订号发起下一次同步。
func syncWithWait(ctx context.Context, c *control, values ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(ctx, "POST", "/api/sync", strings.NewReader(sampleReport))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, value := range values {
		r.Header.Add("X-ClearTone-Wait", value)
	}
	w := httptest.NewRecorder()
	c.syncDevice(w, r)
	return w
}

// TestSyncWaitHeader 只有唯一且完全匹配的版本才等待，超时也只记录到达时的心跳。
func TestSyncWaitHeader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, _ := controlFixture(false)
		g := c.target.Generation
		wait := fmt.Sprintf("%d %d %d", g, g, g)
		want := fmt.Sprintf("%d 0 5 %d %d -", g, g, g)
		start := time.Now()
		for _, values := range [][]string{
			nil, {""}, {"0" + wait}, {wait, wait}, {wait + ", " + wait},
			{fmt.Sprintf("0 %d %d", g, g)}, {fmt.Sprintf("%d 0 %d", g, g)}, {fmt.Sprintf("%d %d 0", g, g)},
		} {
			w := syncWithWait(t.Context(), c, values...)
			if w.Code != 200 || w.Body.String() != want || time.Since(start) != 0 {
				t.Fatalf("请求头 %q 未立即返回当前目标", values)
			}
		}
		w := syncWithWait(t.Context(), c, wait)
		s := readSnapshot(t, controlRequest(c.state, "", ""))
		if w.Code != 200 || w.Body.String() != want || time.Since(start) != 500*time.Millisecond || s.AgeMs != 500 {
			t.Fatalf("等待超时或心跳计时异常，耗时 %v，心跳 %d ms，响应 %q", time.Since(start), s.AgeMs, w.Body.String())
		}
	})
}

// TestSyncWaitBroadcast 每次成功控制都立即唤醒全部等待者，状态读取和错误指令不触发唤醒。
func TestSyncWaitBroadcast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, id := controlFixture(false)
		for _, command := range []string{"play&track=" + id, "pause", "volume&value=12", "resume", "stop"} {
			fields := strings.Fields(controlRequest(c.syncDevice, sampleReport, "").Body.String())
			wait := fields[0] + " " + fields[3] + " " + fields[4]
			done := make(chan *httptest.ResponseRecorder, 2)
			start := time.Now()
			for range cap(done) {
				go func() { done <- syncWithWait(t.Context(), c, wait) }()
			}
			synctest.Wait()
			controlRequest(c.change, "action=volume&value=61", "")
			readSnapshot(t, controlRequest(c.state, "", ""))
			synctest.Wait()
			if len(done) != 0 {
				t.Fatalf("%s 之前意外结束等待", command)
			}
			readSnapshot(t, controlRequest(c.change, "action="+command, ""))
			want := controlRequest(c.syncDevice, sampleReport, "").Body.String()
			for range cap(done) {
				w := <-done
				if w.Code != 200 || w.Body.String() != want || time.Since(start) != 0 {
					t.Fatalf("%s 未及时返回最新目标，耗时 %v，响应 %q", command, time.Since(start), w.Body.String())
				}
			}
		}
	})
}

// TestSyncWaitCancel 等待中已能看到新报告，设备断开应立即释放请求。
func TestSyncWaitCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, _ := controlFixture(false)
		g := c.target.Generation
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		done := make(chan struct{})
		go func() {
			syncWithWait(ctx, c, fmt.Sprintf("%d %d %d", g, g, g))
			close(done)
		}()
		synctest.Wait()
		if !readSnapshot(t, controlRequest(c.state, "", "")).Online {
			t.Fatal("等待前未更新心跳")
		}
		select {
		case <-done:
			t.Fatal("取消前意外结束等待")
		default:
		}
		cancel()
		<-done
		if time.Since(start) != 0 {
			t.Fatal("请求取消后没有立即结束等待")
		}
	})
}
