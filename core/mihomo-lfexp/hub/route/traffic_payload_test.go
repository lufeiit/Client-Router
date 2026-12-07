package route

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

// TestTrafficSampleCarriesProxyBuckets 锁住 /traffic 的字段约定：Web UI 的
// 「仅代理」开关读 proxyUp/proxyDown，内核一旦少发这几个字段，前端会恒显示
// 0 B/s（2026-10-07 实盘事故）。同时验证 DIRECT 流量不计入代理桶。
func TestTrafficSampleCarriesProxyBuckets(t *testing.T) {
	m := statistic.DefaultManager
	m.ResetStatistic()
	defer m.ResetStatistic()

	m.PushUploaded("DIRECT", 1000)
	m.PushDownloaded("DIRECT", 2000)
	m.PushUploaded("HK (IPV6) 香港 07", 3000)
	m.PushDownloaded("HK (IPV6) 香港 07", 4000)

	payload := trafficSample(m)
	if payload.ProxyUpTotal != 3000 || payload.ProxyDownTotal != 4000 {
		t.Fatalf("代理累计桶错误：up=%d down=%d（DIRECT 不应计入）", payload.ProxyUpTotal, payload.ProxyDownTotal)
	}
	if payload.UpTotal != 4000 || payload.DownTotal != 6000 {
		t.Fatalf("总累计桶错误：up=%d down=%d", payload.UpTotal, payload.DownTotal)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	for _, key := range []string{`"proxyUp":`, `"proxyDown":`, `"proxyUpTotal":`, `"proxyDownTotal":`} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("响应缺字段 %s：%s", key, raw)
		}
	}
}
