package constant

import "context"

// probeKey 是「这次拨号来自 url-test / 延迟测试探测」的 ctx 标记。
//
// 背景（2026-09-19，移植自 iOS 内核，对应跨端对比 #2）：url-test 会周期性对**全部
// 成员**拨号（本网实测 151+ 节点），这些会话探完即闲，却会被会话池当成「可复用缓存」
// 留在 idle 里。路由侧是**每个节点一个池**，闲会话累积起来尤其贵。
//
// 因此探测统一在 adapter.Proxy.URLTest 这个单点上打标（它同时覆盖后台健康检查与 API
// 延迟测试），出站读到标记后走「一次性连接」：不取池、不归还 idle、不触发预热
// 业务流量不经过 URLTest，因此复用行为不变。
type probeKey struct{}

// WithProbe 给 ctx 打上探测标记（幂等：重复调用返回同一个 ctx）。
func WithProbe(ctx context.Context) context.Context {
	if IsProbe(ctx) {
		return ctx
	}
	return context.WithValue(ctx, probeKey{}, true)
}

// IsProbe 判断 ctx 是否带探测标记。
func IsProbe(ctx context.Context) bool {
	v, _ := ctx.Value(probeKey{}).(bool)
	return v
}
