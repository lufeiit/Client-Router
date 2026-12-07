package nat

import (
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// trackLocalConnLimits restores the defaults after a test that changes them.
// The live/recycled counters are package level (one nat table per process in
// production), so a test resets them to stay independent of the others.
func trackLocalConnLimits(t *testing.T) {
	t.Helper()
	SetLocalConnLimits(0, 0)
	SetAutoLocalConnLimits(0, 0)
	localConns.Store(0)
	recycledLocalConns.Store(0)
	t.Cleanup(func() {
		SetLocalConnLimits(0, 0)
		SetAutoLocalConnLimits(0, 0)
		localConns.Store(0)
		recycledLocalConns.Store(0)
	})
}

// isClosed reports whether the socket was closed: a closed socket returns
// net.ErrClosed immediately, an open one times out.
func isClosed(conn *net.UDPConn) bool {
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	buffer := make([]byte, 1)
	_, err := conn.Read(buffer)
	return errors.Is(err, net.ErrClosed)
}

func newSocket(t *testing.T) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatalf("ListenUDP() error = %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func createEntry(t *testing.T, table *Table, key string) {
	t.Helper()
	if _, _, err := table.GetOrCreate(key, func() C.PacketSender { return &fakeSender{} }); err != nil {
		t.Fatalf("GetOrCreate(%q) error = %v", key, err)
	}
}

// 优先级：显式（环境变量/测试）> memguard 推导 > 内置默认。
func TestLocalConnLimitPrecedence(t *testing.T) {
	trackLocalConnLimits(t)
	// 1) 都没有：内置默认。
	SetLocalConnLimits(0, 0)
	SetAutoLocalConnLimits(0, 0)
	if _, perSession, global, _ := LocalConnStats(); perSession != DefaultMaxLocalConnsPerSession || global != DefaultMaxLocalConnsGlobal {
		t.Fatalf("默认配额 = %d/%d，期望 %d/%d", perSession, global, DefaultMaxLocalConnsPerSession, DefaultMaxLocalConnsGlobal)
	}
	// 2) 只有推导值：用它。
	SetAutoLocalConnLimits(64, 320)
	if _, perSession, global, _ := LocalConnStats(); perSession != 64 || global != 320 {
		t.Fatalf("推导配额 = %d/%d，期望 64/320", perSession, global)
	}
	// 3) 显式值覆盖推导值（人为决策优先）。
	SetLocalConnLimits(8, 128)
	if _, perSession, global, _ := LocalConnStats(); perSession != 8 || global != 128 {
		t.Fatalf("显式配额 = %d/%d，期望 8/128", perSession, global)
	}
	// 4) 负值 = 不限制。
	SetLocalConnLimits(-1, -1)
	if _, perSession, global, _ := LocalConnStats(); perSession != -1 || global != -1 {
		t.Fatalf("不限制配额 = %d/%d，期望 -1/-1", perSession, global)
	}
}

// The observed incident: one P2P device opened thousands of per-peer sockets.
// The session quota cannot see them, so the local socket quota has to recycle
// the oldest instead of letting the router run out of memory.
func TestLocalConnQuotaRecyclesOldestPerSession(t *testing.T) {
	trackLocalConnLimits(t)
	SetLocalConnLimits(2, -1)
	table := New()
	key := "192.168.100.19"
	createEntry(t, table, key)

	sockets := []*net.UDPConn{}
	for index := 0; index < 3; index++ {
		conn := newSocket(t)
		sockets = append(sockets, conn)
		if !table.AddForLocalConn(key, fmt.Sprintf("peer-%d", index), conn) {
			t.Fatalf("AddForLocalConn() rejected a live session")
		}
	}
	if !isClosed(sockets[0]) {
		t.Fatal("the oldest local socket was not recycled")
	}
	if isClosed(sockets[1]) || isClosed(sockets[2]) {
		t.Fatal("recent local sockets must survive")
	}
	if _, perSession, _, _ := LocalConnStats(); perSession != 2 {
		t.Fatalf("per-session limit = %d, want 2", perSession)
	}
	if got := table.countLocalConnTotal(); got != 2 {
		t.Fatalf("live local sockets = %d, want 2", got)
	}
	if _, _, _, recycled := LocalConnStats(); recycled != 1 {
		t.Fatalf("recycled = %d, want 1", recycled)
	}
}

// The global quota protects the router even when several devices misbehave,
// and it takes from the device holding the most sockets first.
func TestLocalConnQuotaGlobalCap(t *testing.T) {
	trackLocalConnLimits(t)
	SetLocalConnLimits(-1, 3)
	table := New()
	createEntry(t, table, "192.168.100.19")
	createEntry(t, table, "192.168.100.4")

	hoarder := newSocket(t)
	if !table.AddForLocalConn("192.168.100.19", "peer-a", hoarder) {
		t.Fatal("AddForLocalConn() rejected a live session")
	}
	for index := 0; index < 2; index++ {
		conn := newSocket(t)
		if !table.AddForLocalConn("192.168.100.19", fmt.Sprintf("peer-b%d", index), conn) {
			t.Fatal("AddForLocalConn() rejected a live session")
		}
	}
	// A second device pushes the total over the global cap; the socket that has
	// to go is the hoarder's oldest one, not the newcomer's.
	newcomer := newSocket(t)
	if !table.AddForLocalConn("192.168.100.4", "peer-c", newcomer) {
		t.Fatal("AddForLocalConn() rejected a live session")
	}
	if !isClosed(hoarder) {
		t.Fatal("the hoarding device's oldest socket was not recycled")
	}
	if isClosed(newcomer) {
		t.Fatal("the new device's socket must not be recycled")
	}
	if got := table.countLocalConnTotal(); got != 3 {
		t.Fatalf("live local sockets = %d, want 3", got)
	}
}

// A socket registered for a session that already vanished must be closed, or
// the caller (which ignores the return value) leaks a socket plus its reader
// goroutine and its 16 KiB buffer.
func TestAddForLocalConnClosesOnMissingSession(t *testing.T) {
	trackLocalConnLimits(t)
	table := New()
	orphan := newSocket(t)
	if table.AddForLocalConn("192.168.100.19", "peer-a", orphan) {
		t.Fatal("AddForLocalConn() accepted an orphan socket")
	}
	if !isClosed(orphan) {
		t.Fatal("the orphan socket was left open")
	}
}

// Removing a session must return its sockets to the counter, otherwise the
// global quota would shrink over time and recycle live sockets.
func TestDeleteReleasesLocalConnCount(t *testing.T) {
	trackLocalConnLimits(t)
	SetLocalConnLimits(-1, 100)
	table := New()
	key := "192.168.100.19"
	createEntry(t, table, key)
	for index := 0; index < 3; index++ {
		if !table.AddForLocalConn(key, fmt.Sprintf("peer-%d", index), newSocket(t)) {
			t.Fatal("AddForLocalConn() rejected a live session")
		}
	}
	before := table.countLocalConnTotal()
	if live, _, _, _ := LocalConnStats(); live != 3 {
		t.Fatalf("counter after 3 adds = %d, want 3", live)
	}
	table.Delete(key)
	if got := table.countLocalConnTotal(); got != 0 {
		t.Fatalf("live local sockets after Delete = %d, want 0 (was %d)", got, before)
	}
	if live, _, _, _ := LocalConnStats(); live != 0 {
		t.Fatalf("counter after Delete = %d, want 0", live)
	}
}
