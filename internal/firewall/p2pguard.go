package firewall

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultP2PTable 是防火墙脚本创建的 nft 表名（scripts/nft-tproxy.sh 里的
// NFT_TABLE）。两处必须一致：这里用它在运行时往里写旁路元素。
const DefaultP2PTable = "router_lfexp"

// DefaultP2PSet 是防火墙脚本里承载「UDP 旁路设备」的集合名。
const DefaultP2PSet = "p2p_bypass"

// DefaultP2PSetV6 是 IPv6 的对应集合（ipv6_addr 不能写进 ipv4_addr 集合）。
const DefaultP2PSetV6 = "p2p_bypass6"

// DefaultP2PInterval 是采样间隔。P2P 的并发是分钟级的，10 秒足够快。
const DefaultP2PInterval = 10 * time.Second

// DefaultP2PRefresh 是同一台设备的最短重写间隔：集合元素自带 10 分钟超时，
// 比刷新间隔长得多，所以不必每次采样都写一遍。
const DefaultP2PRefresh = 60 * time.Second

// UDPStat 是一台设备的 UDP 流统计：并发流数与不同公网对端数。
//
// 两者必须一起看：P2P 的特征是「很多流 + 很多不同对端」，而 DNS 突发、浏览器的
// QUIC 是「很多流 + 极少对端」。
type UDPStat struct {
	Flows int
	Peers int
}

// minP2PPeers 是判定所需的最少不同公网对端数；阈值越大要求越高（见 peerFloor）。
const minP2PPeers = 8

// p2pInfraUDPPorts 是基础设施类 UDP 端口：这些端口上的并发只说明设备在上网
// （DNS、邻居发现、时钟同步、NAT-PMP），与 P2P 无关，必须排除。
var p2pInfraUDPPorts = map[int]bool{
	53:   true, // DNS
	67:   true, // DHCP 服务端
	68:   true, // DHCP 客户端
	123:  true, // NTP
	137:  true, // NetBIOS 名称服务
	138:  true, // NetBIOS 数据报
	1900: true, // SSDP
	3702: true, // WS-Discovery
	5350: true, // NAT-PMP
	5351: true, // PCP
	5353: true, // mDNS
	5355: true, // LLMNR
}

// peerFloor 由阈值推出「至少多少个不同公网对端才算 P2P」：默认阈值 120 对应
// 60 个，真正的 P2P 客户端动辄几百个对端，正常浏览器远达不到。
func peerFloor(threshold int) int {
	if floor := threshold / 2; floor > minP2PPeers {
		return floor
	}
	return minP2PPeers
}

// P2PGuard 把「UDP 并发异常高」的设备请出代理：写进 nft 集合后，脚本里的
// `ip saddr @p2p_bypass meta l4proto udp return` 会让它的 UDP 直连，P2P 停下
// 10 分钟后集合元素自然过期、代理自动恢复。
//
// 为什么不用 nft 的 ct count：实测（249，2026-09-18）在 inet/prerouting 下
// `ct count over N` 的键取自**目的地址**，而 P2P 的每个 peer 都不同，所以同一台
// 设备并发 37 条 UDP 时它也一条都不匹配 —— 同一条链上普通规则命中 613 个包、
// ct count 规则命中 0 个包。因此改为用户态统计 conntrack。
type P2PGuard struct {
	Table string
	Set   string
	// SetV6 是 IPv6 设备使用的集合（与 Set 同表）。
	SetV6     string
	Threshold func() int
	// Active 报告现在是否值得采样（代理没开时写集合毫无意义）。
	Active   func() bool
	Interval time.Duration
	Refresh  time.Duration
	// Locals 返回本机地址（默认 localAddresses），用于跳过路由器自身。
	Locals func() map[string]bool
	// Prefixes 返回局域网网段（默认本机 up 非 loopback 接口的子网）。用它判定
	// 「是不是我们自己的设备」—— IPv6 的 LAN 地址常常是运营商发的全局地址，
	// IsPrivate 判不出来，会整个漏掉 IPv6 设备。
	Prefixes func() []*net.IPNet
	// Sources 返回每台设备的 UDP 统计（默认读 conntrack），测试可替换。
	Sources func() (map[string]UDPStat, error)
	// Exec 执行 nft（测试可替换）。
	Exec func(args ...string) error

	mu     sync.Mutex
	marked map[string]time.Time
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once
}

// NewP2PGuard 组装一个默认配置的守卫。threshold/active 由调用方提供，
// 这样阈值改动立即生效、不必重启守卫。
func NewP2PGuard(threshold func() int, active func() bool) *P2PGuard {
	return &P2PGuard{
		Table:     DefaultP2PTable,
		Set:       DefaultP2PSet,
		SetV6:     DefaultP2PSetV6,
		Threshold: threshold,
		Active:    active,
		Interval:  DefaultP2PInterval,
		Refresh:   DefaultP2PRefresh,
		Locals:    localAddresses,
		Prefixes:  localPrefixes,
		Sources:   UDPSourcesFile,
		Exec:      runNFT,
		marked:    map[string]time.Time{},
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
	}
}

// Start 启动后台采样；重复调用无副作用。
func (g *P2PGuard) Start() {
	if g == nil {
		return
	}
	g.once.Do(func() {
		go func() {
			defer close(g.done)
			ticker := time.NewTicker(g.Interval)
			defer ticker.Stop()
			for {
				select {
				case <-g.stop:
					return
				case <-ticker.C:
					g.Tick()
				}
			}
		}()
	})
}

// Stop 停止采样；重复调用无副作用。
func (g *P2PGuard) Stop() {
	if g == nil {
		return
	}
	select {
	case <-g.stop:
	default:
		close(g.stop)
	}
}

// Tick 采样一次并把超阈值的设备写进旁路集合。导出以便测试与手工触发。
func (g *P2PGuard) Tick() {
	if g == nil || g.Threshold == nil || g.Active == nil {
		return
	}
	threshold := g.Threshold()
	if threshold <= 0 || !g.Active() {
		return
	}
	stats, err := g.Sources()
	if err != nil {
		return
	}
	now := time.Now()
	locals := map[string]bool{}
	if g.Locals != nil {
		locals = g.Locals()
	}
	inLAN := lanMatcher(g.prefixes())
	for _, ip := range offenders(stats, threshold) {
		stat := stats[ip]
		parsed := net.ParseIP(ip)
		if parsed == nil {
			continue
		}
		if locals[ip] {
			// 路由器自身的对外 UDP（DNS/QUIC）天然很多，虽写入也是空转
			// （自己的流量不进 prerouting 链），但集合里出现本机地址会让
			// 排查的人困惑。
			continue
		}
		// 只处理局域网来源：公网对端的并发与我们无关（NAT 回程行也会出现
		// 公网地址），且写进去也不会命中（链首就按入接口放行了）。
		if !inLAN(parsed) {
			continue
		}
		if !g.shouldMark(ip, now) {
			continue
		}
		if err := g.mark(g.setFor(parsed), ip); err != nil {
			// 写失败不算致命：下一轮会重试，内核侧的 socket 配额仍然兜底。
			g.forget(ip)
			continue
		}
		log.Printf("p2pguard: %s 判定为 P2P（UDP 并发 %d、不同对端 %d 个；阈值 %d/%d），其 UDP 改走直连",
			ip, stat.Flows, stat.Peers, threshold, peerFloor(threshold))
	}
}

// prefixes 返回用来判定局域网来源的网段。
func (g *P2PGuard) prefixes() []*net.IPNet {
	if g.Prefixes == nil {
		return nil
	}
	return g.Prefixes()
}

// setFor 按地址族选集合：IPv6 地址写进 ipv4_addr 集合会被内核拒绝。
func (g *P2PGuard) setFor(ip net.IP) string {
	if ip != nil && ip.To4() == nil && g.SetV6 != "" {
		return g.SetV6
	}
	return g.Set
}

// shouldMark 判断这台设备是否需要（重新）写入集合。
func (g *P2PGuard) shouldMark(ip string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	last, ok := g.marked[ip]
	if ok && now.Sub(last) < g.Refresh {
		return false
	}
	return true
}

func (g *P2PGuard) remember(ip string, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.marked[ip] = now
}

func (g *P2PGuard) forget(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.marked, ip)
}

// mark 把设备写进指定的 nft 集合（集合元素自带超时，重复写入即续期）。
func (g *P2PGuard) mark(set, ip string) error {
	argv := []string{"add", "element", "inet", g.Table, set, "{", ip, "}"}
	if err := g.Exec(argv...); err != nil {
		return err
	}
	g.remember(ip, time.Now())
	return nil
}

// offenders 返回「疑似 P2P」的所有来源（按并发从高到低）：两个条件必须同时
// 满足 —— 并发超过阈值，且不同公网对端数达到 peerFloor。只看前者会把 DNS 突发
// 和浏览器 QUIC 一起判进来（实测一台 Mac 117 条流只有 4 个对端）。是否属于
// 局域网、是否本机由调用方过滤 —— 本函数只做「谁在刷」这一个判断。
func offenders(stats map[string]UDPStat, threshold int) []string {
	floor := peerFloor(threshold)
	result := make([]string, 0, len(stats))
	for ip, stat := range stats {
		if stat.Flows <= threshold || stat.Peers < floor {
			continue
		}
		if net.ParseIP(ip) == nil {
			continue
		}
		result = append(result, ip)
	}
	sortByCount(result, stats)
	return result
}

// lanMatcher 用一组网段判定地址是否属于局域网。
func lanMatcher(prefixes []*net.IPNet) func(net.IP) bool {
	return func(ip net.IP) bool {
		if ip == nil {
			return false
		}
		for _, prefix := range prefixes {
			if prefix != nil && prefix.Contains(ip) {
				return true
			}
		}
		return false
	}
}

// localPrefixes 返回本机所有 up、非 loopback 接口的子网 —— 在路由器上这就是
// 局域网网段，IPv6 的 ULA 与运营商全局地址都包含在内。
func localPrefixes() []*net.IPNet {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var result []*net.IPNet
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			if network, ok := address.(*net.IPNet); ok {
				result = append(result, network)
			}
		}
	}
	return result
}

func sortByCount(ips []string, stats map[string]UDPStat) {
	for i := 1; i < len(ips); i++ {
		for j := i; j > 0 && stats[ips[j]].Flows > stats[ips[j-1]].Flows; j-- {
			ips[j], ips[j-1] = ips[j-1], ips[j]
		}
	}
}

// UDPSourcesFile 读取内核 conntrack 表，统计每台设备的 P2P 候选 UDP 流。
func UDPSourcesFile() (map[string]UDPStat, error) {
	file, err := os.Open("/proc/net/nf_conntrack")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return CountUDPFlows(file), nil
}

// CountUDPFlows 解析 conntrack 行，统计每台设备的「P2P 候选 UDP 流」：只算由
// 设备发起、目的为公网、且两个端口都不在 p2pInfraUDPPorts 里的流，并同时给出
// 不同公网对端数（IPv4 与 IPv6 都算）。
//
// 不做「是否局域网」的判断：那是调用方的网段判定（见 lanMatcher）—— IPv6 设备
// 的局域网地址常是运营商发布的全局地址，用 IsPrivate 会整个漏掉。
//
// 回程行天然被排除：conntrack 会把两个方向都打印出来，回程行第一个 src= 是公网
// 对端、dst= 是本机设备，落到「目的必须是公网」这一条上就出局了。
func CountUDPFlows(reader io.Reader) map[string]UDPStat {
	flows := map[string]int{}
	peers := map[string]map[string]bool{}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		// 只关心 UDP：先做一次廉价过滤，避免逐字段解析整张表。
		if !strings.Contains(line, " udp ") {
			continue
		}
		source := firstField(line, "src=")
		if net.ParseIP(source) == nil {
			continue
		}
		peer := firstField(line, "dst=")
		if !publicPeer(net.ParseIP(peer)) {
			continue
		}
		if infraUDPService(line) {
			continue
		}
		flows[source]++
		if peers[source] == nil {
			peers[source] = map[string]bool{}
		}
		peers[source][peer] = true
	}
	stats := make(map[string]UDPStat, len(flows))
	for ip, count := range flows {
		stats[ip] = UDPStat{Flows: count, Peers: len(peers[ip])}
	}
	return stats
}

// infraUDPService 报告这条流是否属于基础设施服务（DNS/NTP/邻居发现/NAT-PMP 等）。
func infraUDPService(line string) bool {
	for _, key := range []string{"sport=", "dport="} {
		port, err := strconv.Atoi(firstField(line, key))
		if err != nil {
			continue
		}
		if p2pInfraUDPPorts[port] {
			return true
		}
	}
	return false
}

// publicPeer 判定目的地址是否算「公网对端」：P2P 的 peer 一定是公网地址，而
// 内网/组播/广播/回环/link-local 都不是（mDNS、SSDP、局域网互传都在此列）。
func publicPeer(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsMulticast() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsPrivate() {
		return false
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 255 {
		return false // 有限广播
	}
	return true
}

// firstField 取 conntrack 行里第一个 `key` 的值（即连接发起方向的值）。
func firstField(line, key string) string {
	index := strings.Index(line, key)
	if index < 0 {
		return ""
	}
	value := line[index+len(key):]
	if end := strings.IndexAny(value, " \t"); end >= 0 {
		value = value[:end]
	}
	return value
}

// localAddresses 返回本机所有地址，用于把路由器自己从旁路候选中排除。
func localAddresses() map[string]bool {
	result := map[string]bool{}
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return result
	}
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok {
			result[network.IP.String()] = true
		}
	}
	return result
}

// runNFT 调用 nft 命令（与防火墙脚本使用的是同一个二进制）。
func runNFT(args ...string) error {
	output, err := exec.Command("nft", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("firewall: nft %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(output)))
	}
	return nil
}
