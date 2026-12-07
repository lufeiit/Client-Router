package hostenv

import "testing"

func TestClassifyKeepsFirmwareInitAndContainerSeparate(t *testing.T) {
	evidence := Evidence{
		PID1:    "procd",
		CGroup:  "0::/docker/abc",
		Machine: "aarch64",
		GOArch:  "arm64",
		Paths: map[string]bool{
			"/etc/rc.common":          true,
			"/jffs":                   true,
			"/data/etc/crontabs/root": true,
		},
		Commands:        map[string]bool{"nft": true},
		Writable:        map[string]bool{},
		MountFileSystem: map[string]string{},
	}
	profile := Classify(evidence)
	if profile.Firmware != FirmwareXiaomi {
		t.Fatalf("firmware = %q, want %q", profile.Firmware, FirmwareXiaomi)
	}
	if profile.InitSystem != InitProcd {
		t.Fatalf("init = %q, want %q", profile.InitSystem, InitProcd)
	}
	if profile.Environment != EnvironmentContainer {
		t.Fatalf("environment = %q, want %q", profile.Environment, EnvironmentContainer)
	}
	if profile.StartupPath != "/opt/router-lfexp/current/scripts/router-start.sh" {
		t.Fatalf("startup = %q", profile.StartupPath)
	}
}

func TestFirmwareStartupPathsMatchInstaller(t *testing.T) {
	tests := []struct {
		firmware string
		want     string
	}{
		{firmware: FirmwarePadavan, want: "/etc/storage/started_script.sh"},
		{firmware: FirmwareASUS, want: "/jffs/.asusrouter"},
		{firmware: FirmwareXiaomi, want: "/data/router_lfexp_init.sh"},
		{firmware: FirmwareNetgear, want: "uci:firewall.router_lfexp"},
	}
	for _, test := range tests {
		got, _ := startupPaths(test.firmware, InitLegacy, EnvironmentHost, Evidence{Paths: map[string]bool{}})
		if got != test.want {
			t.Fatalf("startupPaths(%q) = %q, want %q", test.firmware, got, test.want)
		}
	}
}

func TestASUSScriptsPreferNatStart(t *testing.T) {
	got, _ := startupPaths(FirmwareASUS, InitLegacy, EnvironmentHost, Evidence{Paths: map[string]bool{"/jffs/scripts": true}})
	if got != "/jffs/scripts/nat-start" {
		t.Fatalf("ASUS startup = %q", got)
	}
}

func TestClassifyFirmwarePrecedence(t *testing.T) {
	tests := []struct {
		name     string
		paths    map[string]bool
		writable map[string]bool
		want     string
	}{
		{name: "padavan", paths: map[string]bool{"/etc/storage/started_script.sh": true}, writable: map[string]bool{}, want: FirmwarePadavan},
		{name: "asus over padavan", paths: map[string]bool{"/etc/storage/started_script.sh": true, "/jffs": true}, writable: map[string]bool{}, want: FirmwareASUS},
		{name: "xiaomi over asus", paths: map[string]bool{"/jffs": true, "/data/etc/crontabs/root": true}, writable: map[string]bool{}, want: FirmwareXiaomi},
		{name: "netgear over xiaomi", paths: map[string]bool{"/data/etc/crontabs/root": true}, writable: map[string]bool{"/var/mnt/cfg/firewall": true}, want: FirmwareNetgear},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profile := Classify(Evidence{GOArch: "amd64", Paths: test.paths, Writable: test.writable, Commands: map[string]bool{}, MountFileSystem: map[string]string{}})
			if profile.Firmware != test.want {
				t.Fatalf("firmware = %q, want %q", profile.Firmware, test.want)
			}
		})
	}
}

func TestReleaseArchitectureMatchesShellCrashNames(t *testing.T) {
	tests := []struct {
		machine string
		cpu     string
		paths   map[string]bool
		want    string
	}{
		{machine: "x86_64", want: "amd64"},
		{machine: "aarch64", want: "arm64"},
		{machine: "armv7l", cpu: "Features: vfp", paths: map[string]bool{}, want: "armv7"},
		{machine: "armv7l", cpu: "Features: vfp", paths: map[string]bool{"/jffs": true}, want: "armv5"},
		{machine: "mipsle", want: "mipsle-softfloat"},
		{machine: "mips", paths: map[string]bool{}, want: "mipsle-softfloat"},
	}
	for _, test := range tests {
		t.Run(test.machine+test.want, func(t *testing.T) {
			goArch := ""
			if test.machine == "mips" && test.want == "mipsle-softfloat" {
				goArch = "mipsle"
			}
			if got := releaseArch(Evidence{Machine: test.machine, GOArch: goArch, CPUInfo: test.cpu, Paths: test.paths}); got != test.want {
				t.Fatalf("releaseArch() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestStartupPathsCoverSupportedInitSystems(t *testing.T) {
	tests := map[string]string{
		InitProcd:   "/etc/init.d/router-lfexp",
		InitSystemd: "/etc/systemd/system/router-lfexp.service",
		InitOpenRC:  "/etc/init.d/router-lfexp",
		InitS6:      "/etc/s6-overlay/s6-rc.d/router-lfexp",
		InitLegacy:  "crontab:@reboot",
	}
	for initSystem, want := range tests {
		got, _ := startupPaths(FirmwareLinux, initSystem, EnvironmentHost, Evidence{Writable: map[string]bool{}})
		if got != want {
			t.Fatalf("startupPaths(%q) = %q, want %q", initSystem, got, want)
		}
	}
}

func TestLinuxStorageUsesExistingWritableParent(t *testing.T) {
	evidence := Evidence{
		GOArch:          "amd64",
		Paths:           map[string]bool{"/opt": true, "/etc": true},
		Writable:        map[string]bool{"/opt": true, "/etc": true},
		Commands:        map[string]bool{},
		MountFileSystem: map[string]string{"/": "ext4"},
	}
	profile := Classify(evidence)
	if len(profile.Storage) == 0 || !profile.Storage[0].Available || !profile.Storage[0].Writable {
		t.Fatalf("first Linux storage candidate is not usable: %#v", profile.Storage)
	}
}
