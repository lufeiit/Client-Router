// Package clockcheck 用 HTTP Date 多源校准本机时钟偏移。
//
// 为什么不改系统时钟：路由器上改系统时间影响面大（日志、证书、其它服务），
// 客户端只需要让 LFExp 认证的 Hello 时间戳落在服务端 30 秒窗口内。
//
// 不用 NTP：UDP 123 在不少家宽/运营商网络被拦，HTTP Date 更稳，且零额外
// 依赖。多源取中位数，避免单个被劫持的 Date 把偏移带偏。
package clockcheck

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"
)

// MaxTrusted 是允许下发给内核的最大偏移；超过它更像劫持或配置错误。
const MaxTrusted = 7 * 24 * time.Hour

var sources = []string{
	"http://connect.rom.miui.com/generate_204",
	"http://wifi.vivo.com.cn/generate_204",
	"http://www.msftconnecttest.com/connecttest.txt",
	"http://www.baidu.com/",
}

// Probe 返回本机相对可信源的偏移（正数 = 本机慢）。
//
// 强制直连：系统代理/透明代理恰好可能是坏的那条链路；只读 Date 头，
// 不发送任何数据。至少一个样本即可返回，最多采 3 个取中位数。
func Probe(ctx context.Context) (time.Duration, error) {
	client := &http.Client{
		Timeout: 6 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
		},
	}
	samples := make([]time.Duration, 0, 3)
	for _, raw := range sources {
		if len(samples) >= 3 {
			break
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		date := resp.Header.Get("Date")
		_ = resp.Body.Close()
		if date == "" {
			continue
		}
		server, err := http.ParseTime(date)
		if err != nil {
			continue
		}
		skew := server.Sub(time.Now().UTC())
		if skew > MaxTrusted || skew < -MaxTrusted {
			continue
		}
		samples = append(samples, skew)
	}
	if len(samples) == 0 {
		return 0, errors.New("clockcheck: no usable Date sample")
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	return samples[len(samples)/2], nil
}
