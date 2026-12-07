// [LFExp] 证据测试：ECH 外层扩展清单里不得出现 ALPN
//
// 机制（utls v1.8.7 handshake_messages.go，逐行核对过）：
// 内层编码（echInner=true）时，各扩展把「外层也应出现」的类型逐条记进 echOuterExts，
// 最后写入内层 ClientHello 的 extensionECHOuterExtensions(0xfd00) 扩展；外层随后按
// 这份清单构造。ALPN 分支的旧写法 `if echInner { echOuterExts = append(…, extensionALPN) }`
// 会把内层真实 ALPN 记进去 ⇒ **外层 ClientHello 携带内层真实 ALPN**（旁观者可识别真实
// 协议）；官方 v1.8.7 把它改成 `if echInner && false {`（恒不记录）。
//
// 我们的副本此前（以及节点端到 2026-09-13 为止）仍是旧写法，本次随 utls 升到 v1.8.7
// 一并修正。
//
// A/B：把该行改回 `if echInner {`（= v1.8.4 行为）⇒ 本用例红。
// 正向对照：psk_key_exchange_modes 属于「外层也应有」的扩展，必须出现在清单里，
// 用来确认解析没失效（防止断言变成永远通过的空壳）。

package tls

import (
	"bytes"
	"testing"
)

func TestECHInnerOuterExtsOmitsALPN(t *testing.T) {
	m := &clientHelloMsg{
		vers:               VersionTLS12,
		random:             bytes.Repeat([]byte{0xA5}, 32),
		sessionId:          bytes.Repeat([]byte{0x11}, 32),
		cipherSuites:       []uint16{TLS_AES_128_GCM_SHA256},
		compressionMethods: []uint8{0},
		supportedVersions:  []uint16{VersionTLS13},
		keyShares:          []keyShare{{group: CurveID(29) /* x25519 */, data: bytes.Repeat([]byte{0x22}, 32)}},
		alpnProtocols:      []string{"h2", "http/1.1"},
		pskModes:           []uint8{pskModeDHE},
	}

	// 内层编码：这一步会把「外层扩展清单」写进内层 hello
	raw, err := m.marshalMsgReorderOuterExts(true, nil)
	if err != nil {
		t.Fatalf("内层 ClientHello 序列化失败: %v", err)
	}
	exts, ok := parseECHOuterExtensions(raw)
	if !ok {
		t.Fatal("内层 ClientHello 里没找到 extensionECHOuterExtensions(0xfd00)：编码结构已变，请复核本用例")
	}
	for _, e := range exts {
		if e == extensionALPN {
			t.Fatalf("外层扩展清单包含 ALPN(0x0010)：外层 ClientHello 会携带内层真实 ALPN ⇒ 泄漏；"+
				"该行应为官方的 `if echInner && false {`。实际清单 %#x", exts)
		}
	}
	found := false
	for _, e := range exts {
		if e == extensionPSKModes {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("清单里没有 psk_key_exchange_modes：解析失效，请复核本用例（实际清单 %#x）", exts)
	}
}

// parseECHOuterExtensions 按 ClientHello 结构定位 extensionECHOuterExtensions 并取出其类型清单。
func parseECHOuterExtensions(b []byte) ([]uint16, bool) {
	// 4 字节握手头 + 2 字节版本 + 32 字节 random
	if len(b) < 4+2+32 {
		return nil, false
	}
	p := 4 + 2 + 32
	// sessionId
	if p+1 > len(b) {
		return nil, false
	}
	p += 1 + int(b[p])
	// cipherSuites
	if p+2 > len(b) {
		return nil, false
	}
	p += 2 + (int(b[p])<<8 | int(b[p+1]))
	// compressionMethods
	if p+1 > len(b) {
		return nil, false
	}
	p += 1 + int(b[p])
	// extensions 总长
	if p+2 > len(b) {
		return nil, false
	}
	end := p + 2 + (int(b[p])<<8 | int(b[p+1]))
	p += 2
	if end > len(b) {
		return nil, false
	}
	for p+4 <= end {
		typ := uint16(b[p])<<8 | uint16(b[p+1])
		l := int(b[p+2])<<8 | int(b[p+3])
		if p+4+l > end {
			return nil, false
		}
		if typ == extensionECHOuterExtensions {
			if l < 1 {
				return nil, false
			}
			listLen := int(b[p+4])
			if 1+listLen > l {
				return nil, false
			}
			var out []uint16
			for q := p + 5; q+1 < p+5+listLen; q += 2 {
				out = append(out, uint16(b[q])<<8|uint16(b[q+1]))
			}
			return out, true
		}
		p += 4 + l
	}
	return nil, false
}
