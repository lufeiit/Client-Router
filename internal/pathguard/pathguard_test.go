package pathguard

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateDirectoryRejectsProtectedRoots(t *testing.T) {
	for _, path := range []string{"/", "/etc", "/opt", "/run", "relative"} {
		if _, err := ValidateDirectory(path); err == nil {
			t.Fatalf("ValidateDirectory(%q) succeeded", path)
		}
	}
}

func TestValidateDirectoryRejectsSymbolicLinkParent(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	link := filepath.Join(root, "router-lfexp")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateDirectory(filepath.Join(link, "data")); err == nil {
		t.Fatal("ValidateDirectory accepted a symbolic-link parent")
	}
}

func TestRequireChild(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "router-lfexp")
	if _, err := RequireChild(parent, filepath.Join(parent, "core")); err != nil {
		t.Fatalf("RequireChild() error = %v", err)
	}
	if _, err := RequireChild(parent, t.TempDir()); err == nil {
		t.Fatal("RequireChild accepted an unrelated directory")
	}
}

func TestValidateDirectoryRejectsUnownedSubdirectory(t *testing.T) {
	if _, err := ValidateDirectory("/etc/ssh"); err == nil {
		t.Fatal("ValidateDirectory accepted /etc/ssh")
	}
}

func TestValidateSocket(t *testing.T) {
	valid := filepath.Join(t.TempDir(), "router-lfexp", "config.sock")
	if _, err := ValidateSocket(valid); err != nil {
		t.Fatalf("ValidateSocket() error = %v", err)
	}
	for _, path := range []string{"/etc/passwd", filepath.Join(t.TempDir(), "config.sock"), filepath.Join(t.TempDir(), "router-lfexp", "other.sock")} {
		if _, err := ValidateSocket(path); err == nil {
			t.Fatalf("ValidateSocket(%q) succeeded", path)
		}
	}
}
