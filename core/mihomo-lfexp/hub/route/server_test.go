package route

import (
	"sort"
	"strings"
	"testing"

	"github.com/metacubex/chi"
	"github.com/metacubex/http"
)

// TestRouterMountsLFExpObservationRoutes 锁住 /nat 与 /mem 的挂载。
//
// 这两个 router 曾经只被定义、没人 Mount：接口静态存在、运行时 404，而且不会有
// 编译错误 —— 表现是「部署了新内核，想查实时配额却发现什么都没有」。所以这里
// 遍历真正注册出来的路由表断言它们存在（前缀匹配，不依赖 chi 的 pattern 写法）。
func TestRouterMountsLFExpObservationRoutes(t *testing.T) {
	mounted := map[string]bool{}
	err := chi.Walk(router(false, "", "", Cors{}),
		func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			mounted[route] = true
			return nil
		})
	if err != nil {
		t.Fatalf("遍历路由失败: %v", err)
	}

	hasMount := func(prefix string) bool {
		for route := range mounted {
			if route == prefix || strings.HasPrefix(route, prefix+"/") {
				return true
			}
		}
		return false
	}
	for _, prefix := range []string{"/mem", "/nat"} {
		if !hasMount(prefix) {
			all := make([]string, 0, len(mounted))
			for route := range mounted {
				all = append(all, route)
			}
			sort.Strings(all)
			t.Errorf("%s 未挂载：观测接口定义了就必须在 router() 里 Mount（已注册 %d 条：%v）",
				prefix, len(all), all)
		}
	}
}
