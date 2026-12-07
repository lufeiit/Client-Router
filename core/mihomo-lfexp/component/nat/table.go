package nat

import (
	"net"
	"sync"
	"sync/atomic"

	"github.com/metacubex/mihomo/common/xsync"
	C "github.com/metacubex/mihomo/constant"
)

type Table struct {
	mapping xsync.Map[string, *entry]

	guard *guard

	// localConnSeq 给每条本地 socket 编号，超限时按序号回收最旧的（近似 LRU）。
	localConnSeq atomic.Uint64
}

// localConn 一条「客户端 → peer」的本地 socket。seq 用于超限时选受害者：
// Close 之后 listener/tproxy 的读协程会因 net.ErrClosed 退出并归还缓冲。
type localConn struct {
	conn *net.UDPConn
	seq  uint64
}

// entry 一条 NAT 会话。除 PacketSender 外还持有"可被外部回收"的状态：
// 全局超限时由回收逻辑主动断开（shutdown），会话协程随即自行退出。
type entry struct {
	C.PacketSender
	LocalUDPConnMap xsync.Map[string, *localConn]
	LocalLockMap    xsync.Map[string, *sync.Cond]

	mu     sync.Mutex
	closer func()
	closed bool
}

// attachCloser 由会话协程在拿到真实 PacketConn 后登记断开方法；
// 若本会话已被判定回收，则立即断开（不能把资源留在无人回收的协程里）。
func (e *entry) attachCloser(closer func()) {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		closer()
		return
	}
	e.closer = closer
	e.mu.Unlock()
}

// shutdown 断开本会话（幂等）
func (e *entry) shutdown() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	closer := e.closer
	e.mu.Unlock()
	if closer != nil {
		closer()
		return
	}
	e.PacketSender.Close()
}

// GetOrCreate 返回会话发送器。第三个返回值为非 nil 时表示本包因容量契约被拒绝，
// 调用方必须丢弃数据包（Drop 以归还缓冲池）。
func (t *Table) GetOrCreate(key string, maker func() C.PacketSender) (C.PacketSender, bool, error) {
	// 快路径：会话已存在，直接复用（每个 UDP 包都会走到这里）
	if item, loaded := t.mapping.Load(key); loaded {
		return item.PacketSender, true, nil
	}
	return t.create(key, maker)
}

func (t *Table) Delete(key string) {
	item, loaded := t.mapping.LoadAndDelete(key)
	if !loaded {
		return // 已被回收或重复删除：计数不能减两次
	}
	t.guard.forget(key)
	// 会话消失时它名下的本地 socket 也一并作废（closeAllLocalCoon 只关不删），
	// 不归还计数会让全局计数越飘越高。
	localConns.Add(-item.countLocalConns())
}

// DeleteIf 仅在 key 仍指向同一个 sender 时删除。
// 会话被回收后同一 key 可能被新会话复用，旧协程收尾时不能误删新会话。
func (t *Table) DeleteIf(key string, sender C.PacketSender) {
	item, loaded := t.mapping.Load(key)
	if !loaded {
		return
	}
	if sender != nil && item.PacketSender != sender {
		return
	}
	t.Delete(key)
}

// AttachCloser 登记会话的断开方法（供回收时立即释放 socket）。
func (t *Table) AttachCloser(key string, closer func()) {
	item, loaded := t.mapping.Load(key)
	if !loaded {
		closer()
		return
	}
	item.attachCloser(closer)
}

func (t *Table) GetForLocalConn(lAddr, rAddr string) *net.UDPConn {
	target, exist := t.getEntry(lAddr)
	if !exist {
		return nil
	}
	item, exist := target.LocalUDPConnMap.Load(rAddr)
	if !exist || item == nil {
		return nil
	}
	return item.conn
}

// AddForLocalConn 登记本地 socket，并在超出配额时回收最旧的。
//
// 会话已消失时返回 false 并**就地关闭 conn**：调用方拿到的 socket 已关闭，
// 写入失败即丢包，而读协程会因 net.ErrClosed 退出，不会留下泄漏。
func (t *Table) AddForLocalConn(lAddr, rAddr string, conn *net.UDPConn) bool {
	target, exist := t.getEntry(lAddr)
	if !exist {
		conn.Close()
		return false
	}
	target.LocalUDPConnMap.Store(rAddr, &localConn{conn: conn, seq: t.localConnSeq.Add(1)})
	localConns.Add(1)
	t.recycleLocalConns(lAddr)
	return true
}

func (t *Table) RangeForLocalConn(lAddr string, f func(key string, value *net.UDPConn) bool) {
	target, exist := t.getEntry(lAddr)
	if !exist {
		return
	}
	target.LocalUDPConnMap.Range(func(key string, value *localConn) bool {
		if value == nil {
			return true
		}
		return f(key, value.conn)
	})
}

// countLocalConns 本会话名下的本地 socket 数。
func (e *entry) countLocalConns() int64 {
	var count int64
	e.LocalUDPConnMap.Range(func(_ string, value *localConn) bool {
		if value != nil {
			count++
		}
		return true
	})
	return count
}

// recycleOldest 回收本会话最旧的一条 socket（无则返回 false）。
func (e *entry) recycleOldest() bool {
	victimKey := ""
	var victim *localConn
	e.LocalUDPConnMap.Range(func(key string, value *localConn) bool {
		if value == nil {
			return true
		}
		if victim == nil || value.seq < victim.seq {
			victimKey, victim = key, value
		}
		return true
	})
	if victim == nil {
		return false
	}
	e.LocalUDPConnMap.Delete(victimKey)
	victim.conn.Close()
	localConns.Add(-1)
	reportLocalConnRecycle()
	return true
}

// countLocalConnTotal 全表实际存活数（计数与实际以实际为准：关闭但未删除的
// socket 会留在映射里，closeAllLocalCoon 就是只关不删）。
func (t *Table) countLocalConnTotal() int64 {
	var total int64
	t.mapping.Range(func(_ string, e *entry) bool {
		total += e.countLocalConns()
		return true
	})
	return total
}

// recycleLocalConns 执行本地 socket 配额：先回收本会话最旧的，仍超全局上限
// 时就从「持有最多 socket 的会话」里继续回收 —— 洪泛的那台设备会先被削。
func (t *Table) recycleLocalConns(keep string) {
	perSession, global := LocalConnLimits()
	if perSession > 0 {
		if target, ok := t.getEntry(keep); ok {
			for target.countLocalConns() > int64(perSession) {
				if !target.recycleOldest() {
					break
				}
			}
		}
	}
	if global <= 0 || localConns.Load() <= int64(global) {
		return
	}
	for t.countLocalConnTotal() > int64(global) {
		if !t.recycleGloballyOldest() {
			break
		}
	}
}

// recycleGloballyOldest 从当前持有最多 socket 的会话里回收最旧的一条。
func (t *Table) recycleGloballyOldest() bool {
	var worst *entry
	var worstCount int64
	t.mapping.Range(func(_ string, e *entry) bool {
		if count := e.countLocalConns(); count > worstCount {
			worst, worstCount = e, count
		}
		return true
	})
	if worst == nil {
		return false
	}
	return worst.recycleOldest()
}

func (t *Table) GetOrCreateLockForLocalConn(lAddr, key string) (*sync.Cond, bool) {
	entry, loaded := t.getEntry(lAddr)
	if !loaded {
		return nil, false
	}
	item, loaded := entry.LocalLockMap.LoadOrStoreFn(key, makeLock)
	return item, loaded
}

func (t *Table) DeleteForLocalConn(lAddr, key string) {
	entry, loaded := t.getEntry(lAddr)
	if !loaded {
		return
	}
	if _, existed := entry.LocalUDPConnMap.LoadAndDelete(key); existed {
		localConns.Add(-1)
	}
}

func (t *Table) DeleteLockForLocalConn(lAddr, key string) {
	entry, loaded := t.getEntry(lAddr)
	if !loaded {
		return
	}
	entry.LocalLockMap.Delete(key)
}

func (t *Table) getEntry(key string) (*entry, bool) {
	return t.mapping.Load(key)
}

func makeLock() *sync.Cond {
	return sync.NewCond(&sync.Mutex{})
}

// New return *Cache
func New() *Table {
	t := &Table{guard: newGuard()}
	registerTable(t)
	return t
}
