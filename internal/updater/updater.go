// Package updater verifies Router LFExp releases by SHA-256 checksums, stages
// assets into a versioned directory, and atomically switches or rolls back the
// current link.
package updater

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"router-lfexp/internal/pathguard"
)

const (
	maxManifestSize = 1 << 20
	maxAssetSize    = 128 << 20
)

var (
	ErrInvalidManifest = errors.New("updater: manifest is invalid")
	ErrRollbackMissing = errors.New("updater: no previous release is available")
	ErrHTTPSRequired   = errors.New("updater: https is required for release/update URLs (REQUIRE_HTTPS=1)")
	versionPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

// requireHTTPS 是 REQUIRE_HTTPS 开关的进程内投影：开启后面板/更新地址必须是
// https。默认关闭（面板与升级地址目前还是 http），由 lfrouterd 在启动时设置。
var requireHTTPS atomic.Bool

// SetRequireHTTPS 设置 https 强制开关（REQUIRE_HTTPS）。开启后 manifest、资产、
// 安装脚本的 URL 都必须是 https。
func SetRequireHTTPS(enabled bool) { requireHTTPS.Store(enabled) }

// Manifest is the release document. Asset SHA-256 checksums are verified
// during Stage().
type Manifest struct {
	Version string  `json:"version"`
	Assets  []Asset `json:"assets"`
}

// Asset is downloaded and hash-checked during Stage().
type Asset struct {
	Path   string `json:"path"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Mode   string `json:"mode"`
}

// Release is a parsed manifest and its origin URL for relative asset URLs.
type Release struct {
	Manifest    Manifest
	ManifestURL *url.URL
}

// Fetch downloads and parses a release manifest. SHA-256 verification happens
// later during asset download in Stage().
func Fetch(ctx context.Context, manifestURL string, client *http.Client) (Release, error) {
	parsedURL, err := url.Parse(manifestURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return Release{}, ErrInvalidManifest
	}
	if requireHTTPS.Load() && parsedURL.Scheme != "https" {
		return Release{}, ErrHTTPSRequired
	}
	httpClient := client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	manifestBytes, err := download(ctx, httpClient, manifestURL, maxManifestSize)
	if err != nil {
		return Release{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return Release{}, ErrInvalidManifest
	}
	if err := validateManifest(manifest); err != nil {
		return Release{}, err
	}
	return Release{Manifest: manifest, ManifestURL: parsedURL}, nil
}

// Stage verifies hashes and stages every release asset under
// prefix/releases/<version>. Existing staged releases are reused only after
// their assets are downloaded again into a new temporary directory.
func Stage(ctx context.Context, release Release, prefix string, client *http.Client) (string, error) {
	if err := validateManifest(release.Manifest); err != nil {
		return "", err
	}
	prefix, err := pathguard.ValidateDirectory(prefix)
	if err != nil {
		return "", fmt.Errorf("updater: invalid release prefix: %w", err)
	}
	releasesDir := filepath.Join(prefix, "releases")
	if err := os.MkdirAll(releasesDir, 0o700); err != nil {
		return "", fmt.Errorf("updater: create releases directory: %w", err)
	}
	temporary, err := os.MkdirTemp(releasesDir, ".stage-")
	if err != nil {
		return "", fmt.Errorf("updater: create staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(temporary) }()
	httpClient := client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	for _, asset := range release.Manifest.Assets {
		assetURL, err := resolveAssetURL(release.ManifestURL, asset.URL)
		if err != nil {
			return "", err
		}
		content, err := download(ctx, httpClient, assetURL, maxAssetSize)
		if err != nil {
			return "", err
		}
		digest := sha256.Sum256(content)
		if !strings.EqualFold(asset.SHA256, hex.EncodeToString(digest[:])) {
			return "", fmt.Errorf("updater: checksum mismatch for %s", asset.Path)
		}
		destination, err := safeReleasePath(temporary, asset.Path)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			return "", fmt.Errorf("updater: create asset directory: %w", err)
		}
		mode, err := parseMode(asset.Mode)
		if err != nil {
			return "", err
		}
		if err := writeAsset(destination, content, mode); err != nil {
			return "", err
		}
	}
	finalPath := filepath.Join(releasesDir, release.Manifest.Version)
	if _, err := os.Lstat(finalPath); err == nil {
		return "", fmt.Errorf("updater: release %s is already staged", release.Manifest.Version)
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("updater: inspect staged release: %w", err)
	}
	if err := os.Rename(temporary, finalPath); err != nil {
		return "", fmt.Errorf("updater: finalize staged release: %w", err)
	}
	return finalPath, nil
}

// Activate atomically switches prefix/current to the staged version. It first
// stores the former target as prefix/previous; health may return an error to
// restore the old target before this function returns.
func Activate(prefix, version string, health func(string) error) error {
	if !versionPattern.MatchString(version) {
		return ErrInvalidManifest
	}
	var err error
	prefix, err = pathguard.ValidateDirectory(prefix)
	if err != nil {
		return fmt.Errorf("updater: invalid release prefix: %w", err)
	}
	target := filepath.Join("releases", version)
	stagedPath := filepath.Join(prefix, target)
	info, err := os.Stat(stagedPath)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("updater: staged release %s is unavailable", version)
	}
	currentPath := filepath.Join(prefix, "current")
	previousPath := filepath.Join(prefix, "previous")
	oldTarget, hasCurrent, err := readLink(currentPath)
	if err != nil {
		return err
	}
	if hasCurrent {
		if err := replaceLink(previousPath, oldTarget); err != nil {
			return err
		}
	}
	if err := replaceLink(currentPath, target); err != nil {
		return err
	}
	if health != nil {
		if err := health(stagedPath); err != nil {
			if hasCurrent {
				_ = replaceLink(currentPath, oldTarget)
			} else {
				// 首次激活（没有旧版本可回退）失败时必须把 current 摘掉：否则下一次
				// 启动仍会选中这个没通过健康检查的候选，而且 previous 不存在，
				// --rollback 也救不回来。
				_ = removeLink(currentPath)
			}
			return fmt.Errorf("updater: candidate health check failed: %w", err)
		}
	}
	return nil
}

// Rollback atomically restores prefix/current from prefix/previous.
func Rollback(prefix string) error {
	var err error
	prefix, err = pathguard.ValidateDirectory(prefix)
	if err != nil {
		return fmt.Errorf("updater: invalid release prefix: %w", err)
	}
	previousTarget, exists, err := readLink(filepath.Join(prefix, "previous"))
	if err != nil {
		return err
	}
	if !exists {
		return ErrRollbackMissing
	}
	return replaceLink(filepath.Join(prefix, "current"), previousTarget)
}

func validateManifest(manifest Manifest) error {
	if !versionPattern.MatchString(manifest.Version) || len(manifest.Assets) == 0 {
		return ErrInvalidManifest
	}
	seen := make(map[string]struct{}, len(manifest.Assets))
	for _, asset := range manifest.Assets {
		if _, err := safeReleasePath("release", asset.Path); err != nil || !allowedAssetPath(asset.Path) {
			return ErrInvalidManifest
		}
		if len(asset.SHA256) != sha256.Size*2 {
			return ErrInvalidManifest
		}
		if _, err := hex.DecodeString(asset.SHA256); err != nil {
			return ErrInvalidManifest
		}
		if asset.URL == "" {
			return ErrInvalidManifest
		}
		if _, exists := seen[asset.Path]; exists {
			return ErrInvalidManifest
		}
		seen[asset.Path] = struct{}{}
	}
	if _, ok := seen["bin/lfrouterd"]; !ok {
		return ErrInvalidManifest
	}
	if _, ok := seen["bin/mihomo-lfexp"]; !ok {
		return ErrInvalidManifest
	}
	return nil
}

func allowedAssetPath(path string) bool {
	return strings.HasPrefix(path, "bin/") || strings.HasPrefix(path, "scripts/") || strings.HasPrefix(path, "web/")
}

func resolveAssetURL(base *url.URL, value string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil {
		return "", ErrInvalidManifest
	}
	if base == nil {
		return "", ErrInvalidManifest
	}
	resolved := base.ResolveReference(parsed)
	if requireHTTPS.Load() && resolved.Scheme != "https" {
		return "", ErrHTTPSRequired
	}
	return resolved.String(), nil
}

func safeReleasePath(root, path string) (string, error) {
	clean := filepath.Clean(path)
	if filepath.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrInvalidManifest
	}
	return filepath.Join(root, clean), nil
}

func parseMode(value string) (os.FileMode, error) {
	if value == "" {
		return 0o700, nil
	}
	parsed, err := strconvParseUint(value, 8, 32)
	if err != nil || parsed&^0o777 != 0 {
		return 0, ErrInvalidManifest
	}
	return os.FileMode(parsed), nil
}

func writeAsset(path string, content []byte, mode os.FileMode) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".asset-")
	if err != nil {
		return fmt.Errorf("updater: create asset: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return nil
}

func readLink(path string) (string, bool, error) {
	target, err := os.Readlink(path)
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("updater: current release must be a symbolic link: %w", err)
	}
	return target, true, nil
}

// removeLink 删除符号链接；链接本来就不存在时不算错误。
func removeLink(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func replaceLink(path, target string) error {
	temporary := path + ".new"
	if err := os.Remove(temporary); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Symlink(target, temporary); err != nil {
		return fmt.Errorf("updater: create release link: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("updater: activate release link: %w", err)
	}
	return nil
}

func download(ctx context.Context, client *http.Client, source string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, ErrInvalidManifest
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("updater: download release data: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("updater: release server returned HTTP %d", response.StatusCode)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > limit {
		return nil, fmt.Errorf("updater: release data exceeds size limit")
	}
	return content, nil
}

func randomSuffix() string {
	value := make([]byte, 4)
	if _, err := rand.Read(value); err != nil {
		return "random"
	}
	return hex.EncodeToString(value)
}

// strconvParseUint is assigned in tests only when necessary; keeping the
// parser here avoids accepting non-octal permissions through fmt parsing.
var strconvParseUint = func(value string, base int, bitSize int) (uint64, error) {
	return strconv.ParseUint(value, base, bitSize)
}
