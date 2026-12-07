// [LFExp] 证据测试：ECH 外层 ClientHello 不得携带 pre_shared_key
//
// 打在哪条真实路径上（utls v1.8.7 源码，已逐行核对）：
//
//	ech.go  computeAndUpdateOuterECHExtension(outer, inner, …)
//	  └─ outer.marshal()                       // marshal() = marshalMsg(false)
//	     且 outer.encryptedClientHello 由 generateOuterECHExt(…) 填成
//	     **真实** ECH 扩展（不是内层标记 []byte{1}）
//
// ⇒ 外层序列化恰好是「echInner=false + encryptedClientHello 非空且≠内层标记」这个组合。
//
// 为什么需要这条断言：
//   utls 里 pre_shared_key 的写入**没有任何 ECH 门控**（官方 v1.8.7 原样），
//   于是外层会把内层真实 PSK identity 一起发出去 ⇒ 旁观者可见握手身份。
//   我们在此组合下跳过 pre_shared_key（内层仍保留，不影响 ECH 下的会话恢复）。
//
// A/B 结论（2026-09-13 实测）：
//   - 我们的副本（带门控）：PASS
//   - 官方 utls v1.8.7 纯净版：FAIL —— 外层携带 pre_shared_key，泄漏成立
//
// 与 TestMarshalUnmarshal/*tls.clientHelloMsg 的关系：那条跑的是通用往返无损性
// （marshalMsg(false) + 随机 ECH 字节），与本测试构造的场景同形，因此在我们带门控
// 的副本上会红 —— 那是"通用不变式"与"ECH 外层脱敏"之间的取舍，不是编码 bug。
// 本测试把取舍的另一半（外层必须脱敏）显式钉住，避免有人为了那条测试而误删门控。

package tls

import (
	"bytes"
	"testing"
)

func TestECHOuterHelloOmitsPSK(t *testing.T) {
	// 外层取值：与 generateOuterECHExt 产出的形态一致（configID/kdf/aead + 长度前缀字段）
	outerECH, err := generateOuterECHExt(0 /*configID*/, 1 /*kdfID*/, 1 /*aeadID*/, nil, make([]byte, 64))
	if err != nil {
		t.Fatalf("构造外层 ECH 扩展失败: %v", err)
	}

	base := &clientHelloMsg{
		vers:                 VersionTLS12,
		random:               bytes.Repeat([]byte{0xA5}, 32),
		sessionId:            bytes.Repeat([]byte{0x11}, 32),
		cipherSuites:         []uint16{TLS_AES_128_GCM_SHA256, TLS_CHACHA20_POLY1305_SHA256},
		compressionMethods:   []uint8{0},
		supportedVersions:    []uint16{VersionTLS13},
		keyShares:            []keyShare{{group: CurveID(29) /* x25519 */, data: bytes.Repeat([]byte{0x22}, 32)}},
		pskModes:             []uint8{pskModeDHE},
		pskIdentities:        []pskIdentity{{label: bytes.Repeat([]byte{0x33}, 32), obfuscatedTicketAge: 7}},
		pskBinders:           [][]byte{bytes.Repeat([]byte{0x44}, 32)},
		encryptedClientHello: outerECH,
	}

	// ① 外层：走 computeAndUpdateOuterECHExtension 里用的同一个 marshal()
	outer := *base
	raw, err := outer.marshal()
	if err != nil {
		t.Fatalf("外层 ClientHello 序列化失败: %v", err)
	}
	var outerGot clientHelloMsg
	if !outerGot.unmarshal(raw) {
		t.Fatal("外层 ClientHello 反序列化失败")
	}
	if len(outerGot.pskIdentities) != 0 || len(outerGot.pskBinders) != 0 {
		t.Fatalf("ECH 外层 ClientHello 携带了 pre_shared_key（identities=%d binders=%d）⇒ "+
			"内层真实 PSK 身份会被旁观者看到；外层编码必须跳过 pre_shared_key",
			len(outerGot.pskIdentities), len(outerGot.pskBinders))
	}

	// ② 内层（标记 []byte{1}）：必须**保留** PSK，否则会破坏 ECH 下的 PSK 会话恢复
	inner := *base
	inner.encryptedClientHello = []byte{byte(innerECHExt)}
	rawInner, err := inner.marshal()
	if err != nil {
		t.Fatalf("内层 ClientHello 序列化失败: %v", err)
	}
	var innerGot clientHelloMsg
	if !innerGot.unmarshal(rawInner) {
		t.Fatal("内层 ClientHello 反序列化失败")
	}
	if len(innerGot.pskIdentities) == 0 {
		t.Fatal("内层 ClientHello 的 pre_shared_key 被丢掉了 ⇒ ECH 下 PSK 会话恢复会失效")
	}

	// ③ 无 ECH 的普通路径：PSK 必须照常保留（不能因为脱敏把正常握手也削掉）
	plain := *base
	plain.encryptedClientHello = nil
	rawPlain, err := plain.marshal()
	if err != nil {
		t.Fatalf("普通 ClientHello 序列化失败: %v", err)
	}
	var plainGot clientHelloMsg
	if !plainGot.unmarshal(rawPlain) {
		t.Fatal("普通 ClientHello 反序列化失败")
	}
	if len(plainGot.pskIdentities) == 0 {
		t.Fatal("普通（无 ECH）ClientHello 的 pre_shared_key 被丢掉了 ⇒ 影响正常会话恢复")
	}
}
