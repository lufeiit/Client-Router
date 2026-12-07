package outbound

import (
	"context"
	"io"
	"net"
	"testing"
)

// 首次读失败（半死会话）时，必须换新会话并重放已写前缀。
func TestRetryConnReplaysBeforeFirstResponse(t *testing.T) {
	a1, b1 := net.Pipe()
	a2, b2 := net.Pipe()
	defer b2.Close()

	dials := 0
	rc := newRetryConn(context.Background(), a1, func(context.Context) (net.Conn, error) {
		dials++
		return a2, nil
	})
	defer rc.Close()

	// 第一次写：b1 消费掉（模拟写入成功但后续链路黑洞）。
	go func() { _, _ = io.Copy(io.Discard, b1) }()
	if _, err := rc.Write([]byte("hello")); err != nil {
		t.Fatalf("first write: %v", err)
	}
	_ = b1.Close() // 模拟入口 reset / 半死

	// 新会话：先读重放的前缀，再回一个响应。
	go func() {
		buf := make([]byte, 5)
		if _, err := io.ReadFull(b2, buf); err != nil || string(buf) != "hello" {
			t.Errorf("replayed prefix = %q err=%v", buf, err)
			return
		}
		_, _ = b2.Write([]byte("world"))
	}()

	got := make([]byte, 5)
	n, err := rc.Read(got)
	if err != nil {
		t.Fatalf("read after replay: %v", err)
	}
	if n != 5 || string(got[:n]) != "world" {
		t.Fatalf("read = %q, want world", got[:n])
	}
	if dials != 1 {
		t.Fatalf("dials = %d, want 1", dials)
	}
}

// 已经收到过服务端数据后不再重放（避免非幂等请求重复执行）。
func TestRetryConnNoReplayAfterResponse(t *testing.T) {
	a1, b1 := net.Pipe()
	defer b1.Close()

	dials := 0
	rc := newRetryConn(context.Background(), a1, func(context.Context) (net.Conn, error) {
		dials++
		return nil, io.ErrClosedPipe
	})
	defer rc.Close()

	go func() { _, _ = io.Copy(io.Discard, b1) }()
	if _, err := rc.Write([]byte("req")); err != nil {
		t.Fatalf("write: %v", err)
	}
	go func() { _, _ = b1.Write([]byte("resp")) }()
	buf := make([]byte, 4)
	if _, err := io.ReadFull(rc, buf); err != nil {
		t.Fatalf("read response: %v", err)
	}

	_ = b1.Close()
	if _, err := rc.Read(buf); err == nil {
		t.Fatal("read after close should fail")
	}
	if dials != 0 {
		t.Fatalf("must not replay after response, dials=%d", dials)
	}
}

// 写前缀超过上限后不再重放（大上传重发不安全）。
func TestRetryConnNoReplayWhenPrefixTooLarge(t *testing.T) {
	a1, b1 := net.Pipe()
	defer b1.Close()

	dials := 0
	rc := newRetryConn(context.Background(), a1, func(context.Context) (net.Conn, error) {
		dials++
		return nil, io.ErrClosedPipe
	})
	defer rc.Close()

	go func() { _, _ = io.Copy(io.Discard, b1) }()
	big := make([]byte, retryMaxPrefix+1)
	if _, err := rc.Write(big); err != nil {
		t.Fatalf("write big: %v", err)
	}
	_ = b1.Close()
	if _, err := rc.Read(make([]byte, 1)); err == nil {
		t.Fatal("read after close should fail")
	}
	if dials != 0 {
		t.Fatalf("must not replay oversized prefix, dials=%d", dials)
	}
}
