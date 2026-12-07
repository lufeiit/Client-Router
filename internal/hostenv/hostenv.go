// Package hostenv detects router firmware, init systems, release architecture,
// persistent storage candidates, and startup integration points independently.
package hostenv

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	FirmwarePadavan      = "padavan"
	FirmwareASUS         = "asus"
	FirmwareXiaomi       = "xiaomi-snapshot"
	FirmwareNetgear      = "netgear-snapshot"
	FirmwareOpenWrt      = "openwrt"
	FirmwareLinux        = "linux"
	FirmwareUnknown      = "unknown"
	InitProcd            = "procd"
	InitSystemd          = "systemd"
	InitOpenRC           = "openrc"
	InitS6               = "s6"
	InitLegacy           = "legacy"
	EnvironmentHost      = "host"
	EnvironmentContainer = "container"
)

// Evidence contains read-only facts collected from a host. Keeping
// classification separate makes overlapping firmware markers testable.
type Evidence struct {
	PID1            string
	CGroup          string
	Machine         string
	GOArch          string
	CPUInfo         string
	Paths           map[string]bool
	Commands        map[string]bool
	Writable        map[string]bool
	MountFileSystem map[string]string
}

// StorageCandidate describes a platform-appropriate persistent installation
// root. Selection is left to the installer when more than one is viable.
type StorageCandidate struct {
	Path       string `json:"path"`
	Available  bool   `json:"available"`
	Writable   bool   `json:"writable"`
	FileSystem string `json:"file_system,omitempty"`
	Preferred  bool   `json:"preferred"`
}

// Profile is the complete, non-destructive detection result.
type Profile struct {
	Kernel             string             `json:"kernel"`
	Machine            string             `json:"machine"`
	ReleaseArch        string             `json:"release_arch"`
	Firmware           string             `json:"firmware"`
	Environment        string             `json:"environment"`
	InitSystem         string             `json:"init_system"`
	RuntimeDir         string             `json:"runtime_dir"`
	StartupPath        string             `json:"startup_path"`
	StartupAlternative []string           `json:"startup_alternatives,omitempty"`
	Storage            []StorageCandidate `json:"storage"`
	FirewallBackends   []string           `json:"firewall_backends,omitempty"`
	Evidence           []string           `json:"evidence"`
}

// Detect collects host evidence below root and classifies it without changing
// services, firewall rules, mounts, or startup files.
func Detect(root string) (Profile, error) {
	evidence, err := collect(root)
	if err != nil {
		return Profile{}, err
	}
	profile := Classify(evidence)
	profile.Kernel = runtime.GOOS
	return profile, nil
}

// Classify applies ShellCrash-compatible precedence while retaining firmware,
// init, and container environment as separate dimensions.
func Classify(evidence Evidence) Profile {
	profile := Profile{
		Kernel:      "linux",
		Machine:     evidence.Machine,
		ReleaseArch: releaseArch(evidence),
		Environment: EnvironmentHost,
		RuntimeDir:  "/tmp/router-lfexp",
	}

	container := containsAny(strings.ToLower(evidence.CGroup), "docker", "lxc", "kubepods", "crio", "containerd") || evidence.Paths["/.dockerenv"] || evidence.Paths["/run/.containerenv"]
	if container {
		profile.Environment = EnvironmentContainer
		profile.Evidence = append(profile.Evidence, "container marker")
	}

	// ShellCrash's assignment order makes later markers win.
	switch {
	case evidence.Writable["/var/mnt/cfg/firewall"]:
		profile.Firmware = FirmwareNetgear
		profile.Evidence = append(profile.Evidence, "/var/mnt/cfg/firewall writable")
	case evidence.Paths["/data/etc/crontabs/root"]:
		profile.Firmware = FirmwareXiaomi
		profile.Evidence = append(profile.Evidence, "/data/etc/crontabs/root")
	case evidence.Paths["/jffs"]:
		profile.Firmware = FirmwareASUS
		profile.Evidence = append(profile.Evidence, "/jffs")
	case evidence.Paths["/etc/storage/started_script.sh"]:
		profile.Firmware = FirmwarePadavan
		profile.Evidence = append(profile.Evidence, "/etc/storage/started_script.sh")
	case evidence.Paths["/etc/rc.common"] || evidence.Paths["/etc/openwrt_release"]:
		profile.Firmware = FirmwareOpenWrt
		profile.Evidence = append(profile.Evidence, "OpenWrt marker")
	case evidence.GOArch != "":
		profile.Firmware = FirmwareLinux
	default:
		profile.Firmware = FirmwareUnknown
	}

	switch {
	case evidence.Paths["/etc/rc.common"] && strings.TrimSpace(evidence.PID1) == "procd":
		profile.InitSystem = InitProcd
	case strings.TrimSpace(evidence.PID1) == "systemd" && evidence.Commands["systemctl"]:
		profile.InitSystem = InitSystemd
	case evidence.Commands["rc-status"]:
		profile.InitSystem = InitOpenRC
	case strings.Contains(strings.ToLower(evidence.PID1), "s6") || evidence.Paths["/run/service"]:
		profile.InitSystem = InitS6
	default:
		profile.InitSystem = InitLegacy
	}

	profile.Storage = storageCandidates(profile.Firmware, profile.Environment, evidence)
	profile.StartupPath, profile.StartupAlternative = startupPaths(profile.Firmware, profile.InitSystem, profile.Environment, evidence)
	if evidence.Commands["nft"] {
		profile.FirewallBackends = append(profile.FirewallBackends, "nftables")
	}
	if evidence.Commands["iptables"] {
		profile.FirewallBackends = append(profile.FirewallBackends, "iptables")
	}
	return profile
}

// JSON returns the stable machine-readable profile used by installers.
func (p Profile) JSON() ([]byte, error) {
	return json.MarshalIndent(p, "", "  ")
}

func collect(root string) (Evidence, error) {
	if root == "" {
		root = "/"
	}
	evidence := Evidence{
		GOArch:          runtime.GOARCH,
		Paths:           map[string]bool{},
		Commands:        map[string]bool{},
		Writable:        map[string]bool{},
		MountFileSystem: map[string]string{},
	}
	evidence.PID1 = readText(root, "/proc/1/comm")
	evidence.CGroup = readText(root, "/proc/1/cgroup")
	evidence.CPUInfo = readText(root, "/proc/cpuinfo")
	if root == "/" {
		if value, err := exec.Command("uname", "-m").Output(); err == nil {
			evidence.Machine = strings.TrimSpace(string(value))
		}
	}
	if evidence.Machine == "" {
		evidence.Machine = runtime.GOARCH
	}
	paths := []string{
		"/.dockerenv", "/run/.containerenv", "/run/service", "/etc/rc.common", "/etc/openwrt_release",
		"/etc", "/opt", "/usr", "/usr/local", "/usr/local/lib",
		"/etc/storage/started_script.sh", "/jffs", "/jffs/.asusrouter", "/jffs/scripts",
		"/data/etc/crontabs/root", "/data", "/userdisk", "/data/other_vol", "/var/mnt/cfg/firewall",
		"/tmp/mnt", "/mnt", "/usr/lib/systemd/system", "/etc/systemd/system",
	}
	for _, path := range paths {
		info, err := os.Stat(joinRoot(root, path))
		evidence.Paths[path] = err == nil
		if err == nil {
			target := joinRoot(root, path)
			if !info.IsDir() {
				target = filepath.Dir(target)
			}
			evidence.Writable[path] = writable(target)
		}
	}
	for _, name := range []string{"systemctl", "rc-status", "s6-svc", "nft", "iptables", "ip", "uci", "nvram", "crontab", "cru"} {
		_, err := exec.LookPath(name)
		evidence.Commands[name] = err == nil
	}
	evidence.MountFileSystem = mountTypes(root)
	return evidence, nil
}

func storageCandidates(firmware, environment string, evidence Evidence) []StorageCandidate {
	paths := []string{}
	switch {
	case environment == EnvironmentContainer:
		paths = []string{"/etc/router-lfexp", "/opt/router-lfexp"}
	case firmware == FirmwarePadavan:
		paths = []string{"/etc/storage/router-lfexp"}
	case firmware == FirmwareASUS:
		paths = []string{"/jffs/addons/router-lfexp", "/mnt/router-lfexp", "/tmp/mnt/router-lfexp"}
	case firmware == FirmwareXiaomi:
		paths = []string{"/data/router-lfexp", "/userdisk/router-lfexp", "/data/other_vol/router-lfexp"}
	case firmware == FirmwareNetgear:
		paths = []string{"/tmp/mnt/router-lfexp"}
	case firmware == FirmwareOpenWrt:
		paths = []string{"/etc/router-lfexp", "/opt/router-lfexp", "/mnt/router-lfexp"}
	default:
		paths = []string{"/opt/router-lfexp", "/usr/local/lib/router-lfexp", "/etc/router-lfexp"}
	}
	result := make([]StorageCandidate, 0, len(paths))
	for index, path := range paths {
		base := existingParent(path, evidence.Paths)
		result = append(result, StorageCandidate{
			Path:       path,
			Available:  base != "",
			Writable:   base != "" && evidence.Writable[base],
			FileSystem: fileSystemFor(path, evidence.MountFileSystem),
			Preferred:  index == 0,
		})
	}
	return result
}

func startupPaths(firmware, initSystem, environment string, evidence Evidence) (string, []string) {
	if environment == EnvironmentContainer {
		return "/opt/router-lfexp/current/scripts/router-start.sh", []string{"/opt/router-lfexp/router-lfexp-control"}
	}
	switch firmware {
	case FirmwarePadavan:
		return "/etc/storage/started_script.sh", nil
	case FirmwareASUS:
		alternatives := []string{"/jffs/.asusrouter", "nvram:script_usbmount"}
		if evidence.Paths["/jffs/scripts"] {
			return "/jffs/scripts/nat-start", alternatives
		}
		return "/jffs/.asusrouter", []string{"nvram:script_usbmount"}
	case FirmwareXiaomi:
		return "/data/router_lfexp_init.sh", []string{"uci:firewall.router_lfexp"}
	case FirmwareNetgear:
		return "uci:firewall.router_lfexp", []string{"/var/mnt/cfg/firewall"}
	}
	switch initSystem {
	case InitProcd:
		return "/etc/init.d/router-lfexp", nil
	case InitSystemd:
		if evidence.Writable["/usr/lib/systemd/system"] {
			return "/usr/lib/systemd/system/router-lfexp.service", []string{"/etc/systemd/system/router-lfexp.service"}
		}
		return "/etc/systemd/system/router-lfexp.service", nil
	case InitOpenRC:
		return "/etc/init.d/router-lfexp", nil
	case InitS6:
		return "/etc/s6-overlay/s6-rc.d/router-lfexp", []string{"/run/service/router-lfexp"}
	default:
		return "crontab:@reboot", []string{"crontab:watchdog"}
	}
}

func releaseArch(evidence Evidence) string {
	machine := strings.ToLower(evidence.Machine)
	goArch := strings.ToLower(evidence.GOArch)
	if machine == "" {
		machine = goArch
	}
	switch {
	case strings.Contains(machine, "aarch64"), strings.Contains(machine, "arm64"), strings.Contains(machine, "armv8"):
		return "arm64"
	case strings.Contains(machine, "armv7"):
		if strings.Contains(strings.ToLower(evidence.CPUInfo), "vfp") && !evidence.Paths["/jffs"] {
			return "armv7"
		}
		return "armv5"
	case strings.Contains(machine, "arm"):
		return "armv5"
	case strings.Contains(machine, "x86_64"), strings.Contains(machine, "amd64"):
		return "amd64"
	case strings.Contains(machine, "86"), machine == "386":
		return "386"
	case strings.Contains(machine, "mipsle"), strings.Contains(goArch, "mipsle"):
		return "mipsle-softfloat"
	case strings.Contains(machine, "mips"):
		return "mips-softfloat"
	default:
		return machine
	}
}

func mountTypes(root string) map[string]string {
	result := map[string]string{}
	file, err := os.Open(joinRoot(root, "/proc/mounts"))
	if err != nil {
		return result
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 3 {
			result[fields[1]] = fields[2]
		}
	}
	return result
}

func fileSystemFor(path string, mounts map[string]string) string {
	best := ""
	value := ""
	for mount, fileSystem := range mounts {
		if (path == mount || strings.HasPrefix(path, strings.TrimRight(mount, "/")+"/")) && len(mount) > len(best) {
			best = mount
			value = fileSystem
		}
	}
	return value
}

func readText(root, path string) string {
	value, _ := os.ReadFile(joinRoot(root, path))
	return strings.TrimSpace(string(value))
}

func joinRoot(root, path string) string {
	if root == "/" {
		return path
	}
	return filepath.Join(root, strings.TrimPrefix(path, "/"))
}

func writable(path string) bool {
	// os.Stat + 尝试打开写：兼容所有平台（syscall.Access 在 Windows 不存在）。
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

func existingParent(path string, paths map[string]bool) string {
	for current := path; current != "." && current != "/"; current = filepath.Dir(current) {
		if paths[current] {
			return current
		}
	}
	return ""
}

func containsAny(value string, values ...string) bool {
	for _, candidate := range values {
		if strings.Contains(value, candidate) {
			return true
		}
	}
	return false
}

// Summary produces a compact diagnostic line safe for installation logs.
func (p Profile) Summary() string {
	return fmt.Sprintf("firmware=%s init=%s environment=%s arch=%s startup=%s", p.Firmware, p.InitSystem, p.Environment, p.ReleaseArch, p.StartupPath)
}
