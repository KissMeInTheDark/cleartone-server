package main

import (
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

// TestScanSummary 从固定格式中提取最后一组计数，不向外传递其他内容。
func TestScanSummary(t *testing.T) {
	text := "scan tracks=2 imported=1 reused=1 failed=2 skipped=3 retained=1 io=0 protected=0 cache_invalid=0\n"
	if got := scanSummary(text); got != (scanStatus{State: "done", Imported: 1, Reused: 1, Failed: 2, Retained: 1}) {
		t.Fatalf("扫描汇总异常：%+v", got)
	}
	if got := scanSummary(text + "scan imported=0 reused=0 failed=1 retained=0 protected=1\nother text\n"); got != (scanStatus{State: "protected", Failed: 1}) {
		t.Fatalf("空目录保护异常：%+v", got)
	}
	for _, input := range []string{"", "scan aborted: busy", "error", strings.Replace(text, "failed=2", "failed=-1", 1)} {
		if got := scanSummary(input); got != (scanStatus{State: "error"}) {
			t.Fatalf("无效汇总未被拒绝：%+v", got)
		}
	}
}

// TestScanConcurrency 使用阻塞任务代替外部进程，验证重复请求合并、控制和心跳均可继续。
func TestScanConcurrency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, id := controlFixture(true)
		var calls atomic.Int32
		finish := make(chan struct{})
		c.runScan = func() scanStatus {
			calls.Add(1)
			<-finish
			return scanStatus{State: "done", Imported: 1}
		}
		if s := readSnapshot(t, controlRequest(c.state, "", "")); s.Scan.State != "pending" {
			t.Fatal("监听就绪前不应扫描")
		}
		c.startScan()
		for range 16 {
			go c.startScan()
		}
		synctest.Wait()
		if s := readSnapshot(t, controlRequest(c.change, "action=scan", "")); s.Scan.State != "running" {
			t.Fatal("正在扫描时重复请求应复用当前任务")
		}
		if s := readSnapshot(t, controlRequest(c.change, "action=play&track="+id, "")); !s.Playing {
			t.Fatal("扫描不应阻止控制")
		}
		if w := controlRequest(c.syncDevice, sampleReport, ""); !strings.HasSuffix(w.Body.String(), " "+id) {
			t.Fatal("扫描时设备仍应拿到新目标")
		}
		close(finish)
		synctest.Wait()
		if s := readSnapshot(t, controlRequest(c.state, "", "")); s.Scan.State != "done" || s.Scan.Imported != 1 || calls.Load() != 1 {
			t.Fatal("应只执行一次并公布扫描结果")
		}
		c.startScan()
		synctest.Wait()
		if calls.Load() != 2 {
			t.Fatal("上一次任务完成后应允许再次扫描")
		}
	})
}
