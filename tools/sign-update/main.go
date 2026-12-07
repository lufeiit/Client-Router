// sign-update 为更新链路资产生成 Ed25519 旁挂签名。
//
// 更新客户端（lfrouterd）在执行面板下发的安装脚本与 release manifest 前，
// 会请求 <url>.sig 并用内嵌公钥验签（internal/sigverify）。发布侧用本工具
// 生成那个 .sig 文件：
//
//	LFEXP_SIGN_KEY=<私钥hex> go run ./tools/sign-update install.sh > install.sh.sig
//	LFEXP_SIGN_KEY=<私钥hex> go run ./tools/sign-update manifest.json > manifest.json.sig
//
// 私钥接受两种格式（hex）：64 字节完整私钥，或 32 字节 seed。
// 私钥只存在于发布环境，绝不入库、绝不放进发布产物。
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

func main() {
	raw := strings.TrimSpace(os.Getenv("LFEXP_SIGN_KEY"))
	if raw == "" {
		fatal("LFEXP_SIGN_KEY（Ed25519 私钥 hex，64 或 32 字节）未设置")
	}
	keyBytes, err := hex.DecodeString(raw)
	if err != nil {
		fatal("LFEXP_SIGN_KEY 不是合法 hex: %v", err)
	}
	var priv ed25519.PrivateKey
	switch len(keyBytes) {
	case ed25519.PrivateKeySize:
		priv = ed25519.PrivateKey(keyBytes)
	case ed25519.SeedSize:
		priv = ed25519.NewKeyFromSeed(keyBytes)
	default:
		fatal("LFEXP_SIGN_KEY 长度 %d 不合法（需要 %d 或 %d 字节）", len(keyBytes), ed25519.PrivateKeySize, ed25519.SeedSize)
	}
	if len(os.Args) != 2 {
		fatal("用法: sign-update <文件>")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fatal("读取 %s: %v", os.Args[1], err)
	}
	sig := ed25519.Sign(priv, data)
	fmt.Println(base64.StdEncoding.EncodeToString(sig))
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "sign-update: "+format+"\n", args...)
	os.Exit(1)
}
