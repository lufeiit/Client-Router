package outboundgroup

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/adapter/provider"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"

	"github.com/stretchr/testify/require"
)

func TestURLTestLeavesAnUnmeasuredPickOnceAMemberIsMeasured(t *testing.T) {
	testURLTestRecoveredPick(t, false)
}

func TestURLTestRecoversAfterAllMembersTimeOut(t *testing.T) {
	testURLTestRecoveredPick(t, true)
}

func testURLTestRecoveredPick(t *testing.T, initialTimeout bool) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// URLTest records whole milliseconds; zero is reserved for failure.
		time.Sleep(5 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	proxy := func(name string) C.Proxy {
		return adapter.NewProxy(outbound.NewDirectWithOption(outbound.DirectOption{Name: name}))
	}
	first, measured := proxy("first"), proxy("measured")
	proxies := []C.Proxy{first, measured}
	check := provider.NewHealthCheck(proxies, server.URL, 0, 0, true, nil)
	pd, err := provider.NewCompatibleProvider("p", proxies, check)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pd.Close() })
	group, err := NewURLTest(
		GroupCommonOption{Name: "auto", URL: server.URL},
		URLTestOption{Tolerance: 50},
		proxy("COMPATIBLE"),
		[]P.ProxyProvider{pd},
	)
	require.NoError(t, err)
	if initialTimeout {
		ctx, cancel := context.WithTimeout(context.Background(), 0)
		defer cancel()
		for _, p := range proxies {
			_, err := p.URLTest(ctx, server.URL, nil)
			require.ErrorIs(t, err, context.DeadlineExceeded)
		}
	}
	require.Equal(t, "first", group.Now())

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = measured.URLTest(ctx, server.URL, nil)
	require.NoError(t, err)
	require.NotEqual(t, uint16(math.MaxUint16), measured.LastDelayForTestUrl(server.URL))

	require.Eventually(t, func() bool {
		return group.Now() == "measured"
	}, 3*time.Second, 10*time.Millisecond)
}

// 手动选中的节点不因一次测速失败被跳过：测速失败只影响自动优选排序。
func TestURLTestKeepsManualSelectionAfterFailedProbe(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(5 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	proxy := func(name string) C.Proxy {
		return adapter.NewProxy(outbound.NewDirectWithOption(outbound.DirectOption{Name: name}))
	}
	selected, other := proxy("selected"), proxy("other")
	proxies := []C.Proxy{selected, other}
	check := provider.NewHealthCheck(proxies, server.URL, 0, 0, true, nil)
	pd, err := provider.NewCompatibleProvider("p", proxies, check)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pd.Close() })
	group, err := NewURLTest(
		GroupCommonOption{Name: "auto", URL: server.URL},
		URLTestOption{},
		proxy("COMPATIBLE"),
		[]P.ProxyProvider{pd},
	)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = other.URLTest(ctx, server.URL, nil)
	require.NoError(t, err)
	failed, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	_, err = selected.URLTest(failed, server.URL, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	group.ForceSet("selected")
	require.Equal(t, "selected", group.Now())
}
