package tls

import "testing"

// CVE-2026-56862 回归：状态推进判定的语义必须正确，否则对端可反复发送
// 握手完成后的握手消息（如 KeyUpdate）把 retryCount 刷回 0，绕过
// maxUselessRecords 上限（握手期内存/CPU 被无限消耗）。
//
// 同步自上游 metacubex/tls v0.1.8：
//
//	crypto/tls: do not count handshake messages as state-advancing post-handshake
func TestStateAdvancingRecordCVE202656862(t *testing.T) {
	cases := []struct {
		name              string
		typ               recordType
		handshakeComplete bool
		want              bool
	}{
		{"握手期握手消息=推进", recordTypeHandshake, false, true},
		{"握手后握手消息=不推进（CVE 核心）", recordTypeHandshake, true, false},
		{"应用数据握手后=推进", recordTypeApplicationData, true, true},
		{"应用数据握手前=推进", recordTypeApplicationData, false, true},
		{"Alert=不推进", recordTypeAlert, true, false},
		{"Alert握手期=不推进", recordTypeAlert, false, false},
		{"CCS=不推进", recordTypeChangeCipherSpec, true, false},
		{"CCS握手期=不推进", recordTypeChangeCipherSpec, false, false},
	}
	for _, c := range cases {
		if got := stateAdvancingRecord(c.typ, c.handshakeComplete); got != c.want {
			t.Errorf("%s: stateAdvancingRecord(%d, %v)=%v，期望 %v", c.name, c.typ, c.handshakeComplete, got, c.want)
		}
	}
}
