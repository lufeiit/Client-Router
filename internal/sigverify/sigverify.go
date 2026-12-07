// Package sigverify verifies the project's Ed25519 artifact signatures.
//
// 一把公钥服务两类资产：
//   - OSS 站点配置（brand 包，签名字段内嵌在配置包装里）；
//   - 更新链路（updater 包，install.sh / release manifest 的 <url>.sig 旁挂文件）。
//
// 签名统一为 base64(std) 编码的 Ed25519 签名，覆盖资产原文的精确字节 ——
// 下载方不得在验证前改动或重新格式化内容。公钥随二进制分发；私钥只在
// 发布侧（tools/sign-update 可用它给文件签名，密钥本身绝不入库）。
package sigverify

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// PubKeyHex 是内嵌的 Ed25519 公钥（raw 32 字节 hex），与桌面/安卓/iOS 同值。
// 占位值（PENDING_REPLACE 前缀）表示公钥尚未配置：验签一律失败，绝不放行。
const PubKeyHex = "030b148fb62cccf38d086bf5c3533b21460b5abd592b224ff17f10110121b295"

var (
	ErrPubKeyMissing = errors.New("sigverify: signature public key is not configured")
	ErrBadEncoding   = errors.New("sigverify: malformed signature or public key")
	ErrBadSignature  = errors.New("sigverify: signature verification failed")
)

// Verify 用给定公钥校验 data 的 base64 签名。返回 nil 表示签名有效。
func Verify(pubKeyHex, data string, sigB64 string) error {
	if strings.HasPrefix(strings.TrimSpace(pubKeyHex), "PENDING_REPLACE") {
		return ErrPubKeyMissing
	}
	pub, err := hex.DecodeString(strings.TrimSpace(pubKeyHex))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: public key", ErrBadEncoding)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("%w: signature", ErrBadEncoding)
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), []byte(data), sig) {
		return ErrBadSignature
	}
	return nil
}

// VerifyBuiltIn 用内嵌公钥校验。这是更新链路的默认入口；测试可以
// 直接调 Verify 传入自签公钥。
func VerifyBuiltIn(data string, sigB64 string) error {
	return Verify(PubKeyHex, data, sigB64)
}
