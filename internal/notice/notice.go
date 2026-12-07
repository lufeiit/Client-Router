// Package notice 是**用户可见提示**的唯一口径（与桌面 FlClash 的
// lib/common/user_err.dart 同表、同文案）。
//
// 2026-11-01 对齐要求：
//   - 编号**不显示给用户**，只进日志（便于客服凭文案检索、开发凭编号归类）；
//   - 文案禁止出现：站点名 / 服务器 / 接口 / API / HTTP / 状态码 / 超时 / 面板；
//   - 归因默认在本机（网络、设备、账号状态），绝不写「站点故障」这类甩锅句；
//   - 每条必须给一个本机就能做的动作。
//
// 三族：
//
//	S** 客户端自身   P** 面板返回（账号/订阅/订单/登录）   D** 设备与网络
//
// 编号是对外契约：只增不改不复用。
package notice

// Code 是内部编号（不显示给用户）。
type Code string

const (
	// S 族：客户端自身
	SubTimeout    Code = "S01"
	SubDecrypt    Code = "S02"
	NoNetwork     Code = "S03"
	SubLink       Code = "S04"
	SubNoNodes    Code = "S05"
	NeedUpdate    Code = "S06"
	VpnPermission Code = "S07"
	ClockSkew     Code = "S08"

	// P 族：账号
	DeviceFull        Code = "P11"
	AccountSuspended  Code = "P12"
	AccountRestricted Code = "P13"
	UserNotFound      Code = "P14"

	// P 族：订阅
	SubscriptionExpired       Code = "P21"
	SubscriptionSoldOut       Code = "P22"
	SubscriptionNotRenewable  Code = "P23"
	PeriodUnavailable         Code = "P24"
	ProductSoldOut            Code = "P25"
	PlanNotFound              Code = "P26"
	SubscriptionUnavailable   Code = "P27"
	SubUpdateFailed           Code = "P28"

	// P 族：订单/余额
	UnpaidOrderExists   Code = "P31"
	InsufficientBalance Code = "P32"
	OrderNotFound       Code = "P33"
	OrderCreateFailed   Code = "P34"

	// P 族：登录/会话
	WrongCredentials Code = "P41"
	AuthExpired      Code = "P42"
	ForceUpdate      Code = "P43"
	DeviceBlocked    Code = "P44"
	LinkExpired      Code = "P45"

	// D 族：设备与网络
	NoInternet     Code = "D01"
	DnsFailed      Code = "D02"
	ConnectTimeout Code = "D03"
)

// texts 与桌面 lib/l10n/intl/messages_zh_CN.dart 的对应键逐字一致。
//
// 路由器是「网络出口本身」，所以 S03 的「重启这台设备」在这里写作「重启本路由器」，
// 其余保持同文案 —— 改口径时两端必须一起改。
var texts = map[Code]string{
	SubTimeout:   "刷新有点慢，没成功。可能是网络不太稳。请等一会儿再刷新一次；如果一直这样，重启一下光猫和本路由器再试。",
	SubDecrypt:   "订阅打不开了。通常是账号状态变了，比如改过密码或在别的设备上登录过。请退出登录后重新登录，再刷新订阅。",
	NoNetwork:    "连不上网络。请先重启光猫（拔电 30 秒再插上），再重启本路由器，然后回来重试。",
	SubLink:      "这次没拿到订阅。请检查网络后重新刷新；还不行就退出登录，重新登录一次。",
	SubNoNodes:   "订阅更新了，但里面没有节点。请先确认账号还能正常用（设备数没超、套餐没过期），等 5 分钟再刷新一次。",
	NeedUpdate:   "需要更新到新版本。当前版本已经停止支持，请点下面的按钮更新。",
	VpnPermission: "需要授权才能用。请在系统设置里允许本应用添加 VPN 配置，然后重试。",
	ClockSkew:    "设备时间不对。时间偏差太大会连不上，请打开自动设置时间后再试。",

	DeviceFull:        "设备数满了。你的账号绑定的设备已经到上限了。请在用户中心解绑一台不用的设备，再回来刷新。",
	AccountSuspended:  "账号被停用了。请联系客服恢复，把这一屏截图发过去会更快。",
	AccountRestricted: "账号暂时受限。请联系客服确认原因，截图发过去就行。",
	UserNotFound:      "账号不存在了。可能已经注销，请重新注册或联系客服。",

	SubscriptionExpired:      "套餐到期了。续费后回来刷新订阅就能继续用。",
	SubscriptionSoldOut:      "这个套餐已经停售。请回到套餐列表选一个别的。",
	SubscriptionNotRenewable: "这个套餐不能续费。需要重新购买一个。",
	PeriodUnavailable:        "这个时长暂时买不了。请换一个时长试试。",
	ProductSoldOut:           "这个套餐卖完了。请换一个套餐。",
	PlanNotFound:             "没找到这个套餐。可能已经下架，请回套餐列表重新选。",
	SubscriptionUnavailable:  "订阅暂时用不了。请稍后重新刷新；一直这样请联系客服。",
	SubUpdateFailed:          "订阅更新出错了。请重新刷新一次；还不行就检查网络，重启光猫和本路由器后再试。",

	UnpaidOrderExists:   "还有一笔订单没付。请先去订单里付款或取消，再重新下单。",
	InsufficientBalance: "余额不够。请先充值，再回来购买。",
	OrderNotFound:       "找不到这笔订单。可能已经支付或取消了，请回订单列表看看。",
	OrderCreateFailed:   "下单没成功。请重新提交一次；还不行请联系客服。",

	WrongCredentials: "邮箱或密码不对。请检查后重新输入。",
	AuthExpired:      "登录状态过期了。重新登录一下就好，订阅不会丢。",
	ForceUpdate:      "需要更新到新版本。请更新后再登录。",
	DeviceBlocked:    "当前设备被限制访问。请联系客服，截图发过去就行。",
	LinkExpired:      "这条链接过期了。重新刷新订阅就行。",

	NoInternet:     "这台设备没联网。请先连上 Wi-Fi 或流量再试。",
	DnsFailed:      "网络有点问题。请重启光猫和本路由器，再重启这台设备后重试。",
	ConnectTimeout: "网络太慢或不通。换个网络（比如切到流量）再试一次。",
}

// Text 返回屏上文案；未登记的编号回退到 NoNetwork 那句（宁可给一条能做的动作，
// 也不要把技术句甩给用户）。
func Text(code Code) string {
	if t, ok := texts[code]; ok {
		return t
	}
	return texts[NoNetwork]
}

// Known 报告该编号是否已登记文案。
func Known(code Code) bool {
	_, ok := texts[code]
	return ok
}
