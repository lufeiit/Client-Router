package notice

import (
	"strings"
	"testing"
)

// bannedWords 与桌面 scripts/ci/check-user-messages.sh 同口径：
// 用户看不懂、而且会把锅甩给站点。
var bannedWords = []string{
	"站点", "服务器", "接口", "API", "HTTP", "状态码", "超时", "面板", "exception", "null",
}

// actionWords 每条文案必须给一个用户能做的动作。
var actionWords = []string{
	"请", "重新", "重启", "更新", "解绑", "充值", "续费", "购买", "换", "选", "去", "打开", "检查", "写", "联系",
}

// allCodes 是所有已登记编号（新增编号必须同时补文案，否则这里会失败）。
var allCodes = []Code{
	SubTimeout, SubDecrypt, NoNetwork, SubLink, SubNoNodes, NeedUpdate, VpnPermission, ClockSkew,
	DeviceFull, AccountSuspended, AccountRestricted, UserNotFound,
	SubscriptionExpired, SubscriptionSoldOut, SubscriptionNotRenewable, PeriodUnavailable,
	ProductSoldOut, PlanNotFound, SubscriptionUnavailable, SubUpdateFailed,
	UnpaidOrderExists, InsufficientBalance, OrderNotFound, OrderCreateFailed,
	WrongCredentials, AuthExpired, ForceUpdate, DeviceBlocked, LinkExpired,
	NoInternet, DnsFailed, ConnectTimeout,
}

// TestEveryCodeHasText 每个编号都要有文案，且不能为空。
func TestEveryCodeHasText(t *testing.T) {
	for _, code := range allCodes {
		if !Known(code) {
			t.Fatalf("编号 %s 没有登记文案", code)
		}
		if strings.TrimSpace(Text(code)) == "" {
			t.Fatalf("编号 %s 的文案为空", code)
		}
	}
	if len(texts) != len(allCodes) {
		t.Fatalf("文案表有 %d 条，编号清单有 %d 个（新增编号时两处要一起加）", len(texts), len(allCodes))
	}
}

// TestNoBannedWords 禁用词检查（编号不显示给用户，所以屏上只能是人话）。
func TestNoBannedWords(t *testing.T) {
	for code, text := range texts {
		for _, bad := range bannedWords {
			if strings.Contains(text, bad) {
				t.Fatalf("编号 %s 的文案含禁用词「%s」：%s", code, bad, text)
			}
		}
	}
}

// TestHasAction 每条都要有可执行动作。
func TestHasAction(t *testing.T) {
	for code, text := range texts {
		ok := false
		for _, act := range actionWords {
			if strings.Contains(text, act) {
				ok = true
				break
			}
		}
		if !ok {
			t.Fatalf("编号 %s 的文案没给动作：%s", code, text)
		}
	}
}

// TestUnknownCodeFallsBack 未登记编号不能把技术句甩给用户。
func TestUnknownCodeFallsBack(t *testing.T) {
	got := Text(Code("X99"))
	if got == "" || got != texts[NoNetwork] {
		t.Fatalf("未登记编号应回落到 NoNetwork 文案，got %q", got)
	}
}

// TestCodesAreUnique 编号唯一（只增不改不复用）。
func TestCodesAreUnique(t *testing.T) {
	seen := make(map[Code]bool, len(allCodes))
	for _, code := range allCodes {
		if seen[code] {
			t.Fatalf("编号重复：%s", code)
		}
		seen[code] = true
	}
}
