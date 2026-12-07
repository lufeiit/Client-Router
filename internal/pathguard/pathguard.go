// Package pathguard validates privileged project directories before code
// changes permissions, writes state, or removes runtime content.
package pathguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var protectedRoots = map[string]struct{}{
	"/": {}, "/bin": {}, "/boot": {}, "/data": {}, "/dev": {}, "/etc": {},
	"/home": {}, "/jffs": {}, "/lib": {}, "/lib64": {}, "/mnt": {}, "/opt": {},
	"/proc": {}, "/root": {}, "/run": {}, "/sbin": {}, "/srv": {}, "/sys": {},
	"/tmp": {}, "/usr": {}, "/var": {},
}

// ValidateDirectory accepts an absolute project subdirectory whose existing
// path components are real directories rather than symbolic links.
func ValidateDirectory(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) {
		return "", errors.New("pathguard: an absolute directory is required")
	}
	clean := filepath.Clean(path)
	if _, blocked := protectedRoots[clean]; blocked {
		return "", fmt.Errorf("pathguard: protected system directory %s is not allowed", clean)
	}
	owned := false
	for _, component := range strings.Split(clean, string(filepath.Separator)) {
		if component == "router-lfexp" || strings.HasPrefix(component, "router-lfexp-") {
			owned = true
			break
		}
	}
	if !owned {
		return "", errors.New("pathguard: directory is not project-owned")
	}
	for current := clean; current != string(filepath.Separator); current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("pathguard: inspect %s: %w", current, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("pathguard: symbolic link component %s is not allowed", current)
		}
	}
	return clean, nil
}

// IsTempPath reports whether path lives under the system temp directory (/tmp).
// 小闪存设备把内核本体与运行数据（geo/ASN 规则库）都放在 /tmp：这类路径
// 天然在受保护数据目录之外，安全检查按普通目录校验放行。
func IsTempPath(path string) bool {
	clean := filepath.Clean(strings.TrimSpace(path))
	return clean == "/tmp" || strings.HasPrefix(clean, "/tmp/")
}

// RequireChild verifies child is strictly inside parent after both paths pass
// privileged directory validation.
func RequireChild(parent, child string) (string, error) {
	parentClean, err := ValidateDirectory(parent)
	if err != nil {
		return "", err
	}
	childClean, err := ValidateDirectory(child)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(parentClean, childClean)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("pathguard: child directory must be inside the protected parent")
	}
	return childClean, nil
}

// ValidateSocket restricts the destructive stale-socket replacement path to
// this project's dedicated runtime directory and fixed socket filename.
func ValidateSocket(path string) (string, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) || filepath.Base(path) != "config.sock" {
		return "", errors.New("pathguard: socket must be an absolute config.sock path")
	}
	parent, err := ValidateDirectory(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, "config.sock"), nil
}
