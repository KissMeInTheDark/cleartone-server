package main

import (
	"log"
	"os/exec"
	"strconv"
	"strings"
)

// scanStatus 只向管理端和日志公开固定状态及计数，不暴露路径、命令或进程输出。
type scanStatus struct {
	State    string `json:"state"`
	Imported int    `json:"imported"`
	Reused   int    `json:"reused"`
	Failed   int    `json:"failed"`
	Retained int    `json:"retained"`
}

// startScan 由监听成功或管理员操作触发，重复点击共享当前任务。
func (c *control) startScan() {
	c.mu.Lock()
	if c.runScan == nil || c.scan.State == "running" {
		c.mu.Unlock()
		return
	}
	c.scan = scanStatus{State: "running"}
	c.mu.Unlock()
	go func() {
		result := c.runScan()
		c.mu.Lock()
		c.scan = result
		c.mu.Unlock()
		log.Printf("曲库扫描结束 state=%s imported=%d reused=%d failed=%d retained=%d",
			result.State, result.Imported, result.Reused, result.Failed, result.Retained)
	}()
}

// executeScan 固定工具和参数，仅提供查找转码程序与读取 UTF-8 文件名所需的环境。
func executeScan() scanStatus {
	cmd := exec.Command("/usr/local/bin/cleartone", "scan")
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8"}
	out, err := cmd.Output()
	if err != nil {
		return scanStatus{State: "error"}
	}
	return scanSummary(string(out))
}

// scanSummary 仅解析工具最后一条 scan 汇总，不把诊断文本写入状态。
func scanSummary(output string) scanStatus {
	var summary string
	for line := range strings.Lines(output) {
		if strings.HasPrefix(line, "scan ") {
			summary = line
		}
	}
	s := scanStatus{State: "done"}
	var protected int
	counts := map[string]*int{"imported": &s.Imported, "reused": &s.Reused, "failed": &s.Failed,
		"retained": &s.Retained, "protected": &protected}
	for field := range strings.FieldsSeq(summary) {
		name, text, ok := strings.Cut(field, "=")
		if dst := counts[name]; ok && dst != nil {
			n, err := strconv.ParseUint(text, 10, 31)
			if err != nil {
				return scanStatus{State: "error"}
			}
			*dst = int(n)
			delete(counts, name)
		}
	}
	if len(counts) != 0 || protected > 1 {
		return scanStatus{State: "error"}
	}
	if protected == 1 {
		s.State = "protected"
	}
	return s
}
