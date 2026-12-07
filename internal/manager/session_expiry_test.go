package manager

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"router-lfexp/internal/state"
	"router-lfexp/internal/v2board"
)

// 真机取证（mitu 生产 403 大头）：面板会话死了以后，客户端手里没有可重登的密码
// （密码只存在面板），所以 daemon 能做的是：说清楚「登录已过期，请重新登录」、
// 不再换着站点重试同一认证失败、并且把上一次成功的订阅继续留着跑流量。
func TestRefreshSubscriptionStopsOnDeadPanelSession(t *testing.T) {
	var firstSubscribe, secondSubscribe int

	dead := func(writer http.ResponseWriter) {
		writer.WriteHeader(http.StatusForbidden)
		_, _ = writer.Write([]byte(`{"message":"未登录或登陆已过期"}`))
	}
	first := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/passport/auth/login":
			_, _ = writer.Write([]byte(`{"data":{"auth_data":"first-auth"}}`))
		case "/user/getSubscribe":
			firstSubscribe++
			dead(writer)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/user/getSubscribe":
			secondSubscribe++
			dead(writer)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer second.Close()

	store, err := state.Open(filepath.Join(t.TempDir(), "router-lfexp"))
	if err != nil {
		t.Fatal(err)
	}
	current, err := store.LoadOrInit()
	if err != nil {
		t.Fatal(err)
	}
	current.Site = state.SiteState{APISites: []string{first.URL, second.URL}, SiteName: "Test"}
	if err := store.Save(current); err != nil {
		t.Fatal(err)
	}
	manager, err := New(store, &v2board.Client{HTTPClient: second.Client(), Version: "1.0.0"}, RuntimeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Login(context.Background(), "router@example.test", "password", nil); err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	// 先攒下一份"上一次成功的订阅"，再让它失效——失败轮不能把它清掉。
	seed := cloneRouterState(manager.current)
	seed.Subscription.Ciphertext = "last-good-subscription"
	manager.mu.Lock()
	manager.current = seed
	manager.mu.Unlock()

	err = manager.RefreshSubscription(context.Background())
	if !errors.Is(err, v2board.ErrSessionExpired) {
		t.Fatalf("RefreshSubscription() error = %v, want %v", err, v2board.ErrSessionExpired)
	}
	if firstSubscribe != 1 || secondSubscribe != 0 {
		t.Fatalf("认证失败不该换站点重试：first_subscribe=%d second_subscribe=%d", firstSubscribe, secondSubscribe)
	}
	if manager.current.Subscription.Ciphertext != "last-good-subscription" {
		t.Fatalf("会话失效不能清掉上次成功的订阅：%#v", manager.current.Subscription)
	}
	// 门户订阅失败提示要直接说要重新登录（原先是英文 "v2board: session expired"）。
	if got := manager.Snapshot().SubscriptionError; got != "登录状态过期了。重新登录一下就好，订阅不会丢。" {
		t.Fatalf("subscription_error = %q, want 登录已过期，请重新登录", got)
	}
}

func TestSubscriptionErrorTextForKnownFailures(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		// 2026-11-01 起编号**不显示给用户**，屏上只给人话 + 怎么办
		// （与桌面 lib/common/user_err.dart 同表）。
		{err: v2board.ErrSessionExpired, want: "登录状态过期了。重新登录一下就好，订阅不会丢。"},
		{err: v2board.ErrSubscribeLinkExpired, want: "这次没拿到订阅。请检查网络后重新刷新；还不行就退出登录，重新登录一次。"},
		// S01：超时类
		{err: errors.New("v2board: getSubscribe request: timeout"), want: "刷新有点慢，没成功。可能是网络不太稳。请等一会儿再刷新一次；如果一直这样，重启一下光猫和本路由器再试。"},
		// S02：解密失败
		{err: fmt.Errorf("v2board: decrypt subscription: %w (x-enc=%q)", v2board.ErrInvalidSubscribe, "1"), want: "订阅打不开了。通常是账号状态变了，比如改过密码或在别的设备上登录过。请退出登录后重新登录，再刷新订阅。"},
		// S03：连不上（归因本机，不提站点）
		{err: errors.New("v2board: login request: dial tcp 1.2.3.4:443: connection refused"), want: "连不上网络。请先重启光猫（拔电 30 秒再插上），再重启本路由器，然后回来重试。"},
		// 未归类失败保持原始技术句（细节进日志，用户看到原样）
		{err: errors.New("v2board: getSubscribe response has no subscribe_url"), want: "v2board: getSubscribe response has no subscribe_url"},
	}
	for _, tc := range cases {
		if got := subscriptionErrorText(tc.err); got != tc.want {
			t.Fatalf("subscriptionErrorText(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}
