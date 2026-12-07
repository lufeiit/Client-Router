package lifecycle

import "testing"

// resolveCoreMemLimit 决定给内核的 GOMEMLIMIT 以及它是否算「显式硬顶」：
// 只有真正显式（调用方指定 / 环境变量 / 面板天花板）才是硬顶；兜底默认值必须被标记为
// 非显式，否则内核的 memguard 永远按 64MiB 推导（2026-09-29 的 2G 内存事件）。
func TestResolveCoreMemLimit(t *testing.T) {
	t.Setenv("LFEXP_CORE_GOMEMLIMIT", "")

	limit, explicit := resolveCoreMemLimit(CoreOptions{})
	if limit != defaultCoreMemLimit || explicit {
		t.Fatalf("无任何配置时应返回保守起始值且非显式，得到 %q explicit=%v", limit, explicit)
	}

	limit, explicit = resolveCoreMemLimit(CoreOptions{MemoryLimit: "128MiB"})
	if limit != "128MiB" || !explicit {
		t.Fatalf("调用方指定应视为显式，得到 %q explicit=%v", limit, explicit)
	}

	t.Setenv("LFEXP_CORE_GOMEMLIMIT", "192MiB")
	limit, explicit = resolveCoreMemLimit(CoreOptions{})
	if limit != "192MiB" || !explicit {
		t.Fatalf("环境变量应视为显式，得到 %q explicit=%v", limit, explicit)
	}
	t.Setenv("LFEXP_CORE_GOMEMLIMIT", "")

	// 面板的「内核内存天花板」此前只抬 MaxBudget、没抬 GOMEMLIMIT，导致该设置
	// 从未真正生效；现在它必须直接成为显式硬顶。
	limit, explicit = resolveCoreMemLimit(CoreOptions{MemCeilingMB: 512})
	if limit != "512MiB" || !explicit {
		t.Fatalf("面板天花板应是显式硬顶，得到 %q explicit=%v", limit, explicit)
	}
}
