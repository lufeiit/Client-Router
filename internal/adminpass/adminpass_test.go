package adminpass

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testDir 提供一个通过 pathguard 校验的项目自有目录。
func testDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "router-lfexp")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return dir
}

func TestSetVerifyLifecycle(t *testing.T) {
	store, err := Open(testDir(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if has, err := store.HasPassword(); err != nil || has {
		t.Fatalf("HasPassword initially = %v %v, want false", has, err)
	}
	// 未设置时任何输入都不通过。
	if ok, _ := store.Verify("anything"); ok {
		t.Fatal("Verify before Set must fail")
	}
	if err := store.Set("first-pass", ""); err != nil {
		t.Fatalf("Set initial: %v", err)
	}
	if ok, err := store.Verify("first-pass"); err != nil || !ok {
		t.Fatalf("Verify(correct) = %v %v, want true", ok, err)
	}
	if ok, _ := store.Verify("wrong-pass"); ok {
		t.Fatal("Verify(wrong) must fail")
	}
	// 替换必须验证当前密码。
	if err := store.Set("second-pass", "wrong"); err == nil {
		t.Fatal("Set without current password must fail")
	}
	if err := store.Set("second-pass", "first-pass"); err != nil {
		t.Fatalf("Set with current: %v", err)
	}
	if ok, _ := store.Verify("second-pass"); !ok {
		t.Fatal("Verify(new) after replace must succeed")
	}
	if ok, _ := store.Verify("first-pass"); ok {
		t.Fatal("Verify(old) after replace must fail")
	}
}

func TestSetRejectsShortPasswords(t *testing.T) {
	store, err := Open(testDir(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := store.Set("abc", ""); err == nil {
		t.Fatal("Set(<6 chars) must fail")
	}
	if has, _ := store.HasPassword(); has {
		t.Fatal("a rejected Set must not persist a password")
	}
}

func TestHashFileIsSaltedAndHex(t *testing.T) {
	store, err := Open(testDir(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := store.Set("first-pass", ""); err != nil {
		t.Fatalf("Set: %v", err)
	}
	rawA, err := readForTest(store)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	// 替换时生成新随机盐：同一密码两次 Set 后记录必然不同。
	if err := store.Set("first-pass", "first-pass"); err != nil {
		t.Fatalf("Set replace: %v", err)
	}
	rawB, err := readForTest(store)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if rawA == rawB {
		t.Fatal("re-setting the same password must produce a fresh salt")
	}
	if !strings.HasPrefix(rawA, "v1:") || !strings.HasPrefix(rawB, "v1:") {
		t.Fatalf("record format unexpected: %q / %q", rawA, rawB)
	}
}

func readForTest(s *Store) (string, error) {
	return s.read()
}
