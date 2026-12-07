package manager

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"testing"

	"router-lfexp/internal/notice"
)

// 路由器没有 RTC：断电重启后时间常回到 1970 或固件出厂日期，
// 证书校验必然失败。这类错误以前会被 "TLS handshake" 规则吃成「没网」，
// 把用户引到「检查光猫/路由/网络」的死路上。这里把口径钉住。
func TestSubscriptionErrCodeClockSkew(t *testing.T) {
	expired := x509.CertificateInvalidError{Reason: x509.Expired}

	cases := []struct {
		name string
		err  error
		want notice.Code
	}{
		{
			name: "证书过期（裸 x509 错误）",
			err:  fmt.Errorf("dial tcp 1.2.3.4:443: %w", expired),
			want: notice.ClockSkew,
		},
		{
			name: "证书过期（包在 tls 校验错误里）",
			err:  &tls.CertificateVerificationError{Err: expired},
			want: notice.ClockSkew,
		},
		{
			name: "证书尚未生效",
			err:  &tls.CertificateVerificationError{Err: x509.CertificateInvalidError{Reason: x509.Expired}},
			want: notice.ClockSkew,
		},
		{
			name: "只有字符串的老式错误",
			err:  errors.New("tls: failed to verify certificate: x509: certificate has expired or is not yet valid: current time 2015-01-01T00:00:00Z is before 2026-01-01T00:00:00Z"),
			want: notice.ClockSkew,
		},
	}

	for _, c := range cases {
		if got := subscriptionErrCode(c.err); got != c.want {
			t.Errorf("%s：期望 %s，得到 %s", c.name, c.want, got)
		}
	}
}

// 缺根证书不是时间问题：不能报「设备时间不对」，那会把用户带偏。
func TestSubscriptionErrCodeUnknownAuthorityIsNotClockSkew(t *testing.T) {
	err := fmt.Errorf("tls: %w", x509.UnknownAuthorityError{})
	if got := subscriptionErrCode(err); got == notice.ClockSkew {
		t.Fatalf("缺根证书不应判为 ClockSkew，得到 %s", got)
	}
}

// 时间相关的判定不能把普通的连不上/超时也吞掉。
func TestSubscriptionErrCodeKeepsNetworkClassification(t *testing.T) {
	if got := subscriptionErrCode(errors.New("dial tcp 1.2.3.4:443: connect: connection refused")); got != notice.NoNetwork {
		t.Errorf("connection refused 应判为 NoNetwork，得到 %s", got)
	}
	if got := subscriptionErrCode(errors.New("context deadline exceeded")); got != notice.SubTimeout {
		t.Errorf("deadline exceeded 应判为 SubTimeout，得到 %s", got)
	}
}
