package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"router-lfexp/internal/v2board"
)

// TestVersionMatchesVersionFile 守住「版本只有一个来源」这条不变量。
//
// 背景：版本默认值曾经散落在三处且互不相同（main.go=1.0.5、
// build-release.sh=0.1.0、smoke-router.sh=1.0.5），于是同一份代码在不同构建
// 路径下能产出不同的版本号，而面板拿到的又是 EffectiveVersion 的结果，一旦对
// 不上就极难排查。现在唯一来源是仓库根目录的 VERSION 文件，另外两处脚本也都
// 从它读取；这个测试保证 main.go 的默认值不会悄悄漂走。
func TestVersionMatchesVersionFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "VERSION"))
	if err != nil {
		t.Fatalf("读取仓库 VERSION 文件失败: %v", err)
	}
	want := strings.TrimSpace(string(raw))
	if want == "" {
		t.Fatal("VERSION 文件为空")
	}
	if version != want {
		t.Fatalf("main.version = %q，但 VERSION 文件 = %q；两者必须一致", version, want)
	}
}

// TestVersionIsSemantic 版本必须是 x.y.z 形式。
//
// 这不是洁癖：面板用 v2board.EffectiveVersion(构建版本, 面板最低版本) 决定上报
// 版本，而它内部的 parseSemver 对非 x.y.z 字符串（例如提交哈希）会解析成
// 0.0.0 ⇒ 上报版本直接退化成面板的最低版本，构建版本在界面上彻底不可见。
func TestVersionIsSemantic(t *testing.T) {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		t.Fatalf("版本 %q 不是 x.y.z 形式", version)
	}
	for _, p := range parts {
		if p == "" {
			t.Fatalf("版本 %q 含空段", version)
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				t.Fatalf("版本 %q 含非数字字符 %q", version, string(r))
			}
		}
	}
	// 反证：语义版本必须能"赢过"一个更低的门槛，且不会被解析成 0.0.0。
	if got := v2board.EffectiveVersion(version, "1.0.0"); got != version {
		t.Fatalf("EffectiveVersion(%q, 1.0.0) = %q，期望原样返回（说明版本没被解析成 0.0.0）", version, got)
	}
}
