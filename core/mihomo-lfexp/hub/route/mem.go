package route

import (
	"encoding/json"
	"strconv"

	"github.com/metacubex/mihomo/component/connlimit"
	"github.com/metacubex/mihomo/component/memguard"
	"github.com/metacubex/mihomo/component/nat"
	"github.com/metacubex/mihomo/transport/lfexp/session"

	"github.com/metacubex/chi"
	"github.com/metacubex/chi/render"
	"github.com/metacubex/http"
)

func memRouter() http.Handler {
	r := chi.NewRouter()
	r.Get("/", getMemSnapshot)
	r.Get("/preview", getMemPreview)
	r.Post("/share-limit", setShareLimit)
	return r
}

// setShareLimit 运行时调整会话共享（A/B 验证与运维用，不必重启内核）：
//
//	{"limit":2}           —— 每会话最大共享流数（0 = 退回独占）
//	{"up-limit":4194304}  —— 长上传保护阈值（字节，0 = 不限）
//
// 两者都是热的且只影响之后建立的流，所以可以随时调、随时回退。
func setShareLimit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Limit     *int   `json:"limit"`
		UpLimit   *int64 `json:"up-limit"`
		UpStreams *int   `json:"up-streams"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"message": "invalid body"})
		return
	}
	if body.Limit != nil {
		session.SetSessionShareLimit(*body.Limit)
	}
	if body.UpLimit != nil {
		session.SetShareUpLimit(*body.UpLimit)
	}
	if body.UpStreams != nil {
		session.SetShareUpStreamsLimit(*body.UpStreams)
	}
	render.JSON(w, r, session.ShareStatus())
}

// memPreview 「天花板取某值时各层配额会是多少」。
//
// 与真正下发共用内核里同一套推导（memguard.deriveQuotas），
// 所以界面上的预览值就是启用后的实际值，不会出现"预览/实际"两套公式漂移。
type memPreview struct {
	Quotas     memguard.Quotas `json:"quotas"`
	Source     string          `json:"memory-source"`
	MemTotal   int64           `json:"mem-total"`
	MemAvail   int64           `json:"mem-avail"`
	PerSession int64           `json:"per-session-bytes"`
}

// getMemPreview 参数 ceiling-mb=N（MiB；0/缺省 = 当前设置）。
func getMemPreview(w http.ResponseWriter, r *http.Request) {
	ceilingMB := 0
	if query := r.URL.Query().Get("ceiling-mb"); query != "" {
		if parsed, err := strconv.Atoi(query); err == nil {
			ceilingMB = parsed
		}
	}

	quotas, sample, err := memguard.Preview(ceilingMB)
	if err != nil {
		render.Status(r, http.StatusServiceUnavailable)
		render.JSON(w, r, map[string]string{"message": err.Error()})
		return
	}

	render.JSON(w, r, memPreview{
		Quotas:     quotas,
		Source:     string(sample.Source),
		MemTotal:   sample.Total,
		MemAvail:   sample.Avail,
		PerSession: memguard.Snapshot().PerSession,
	})
}

// memSnapshot 设备治理的完整视图：内存预算怎么算的、各层配额下了多少、
// 闸门到底拦没拦住。
//
// 设计意图（路由器必须能管住下面的设备）：排查"为什么这台设备网速不对"
// 时，需要一次拿到 内存 → 预算 → 配额 → 拒绝计数 的完整链路。
type memSnapshot struct {
	MemGuard memguard.Stats  `json:"memguard"`
	Nat      nat.Stats       `json:"nat"`
	TCP      connlimit.Stats `json:"tcp"`
	Lfexp    lfexpSnapshot   `json:"lfexp"`
}

type lfexpSnapshot struct {
	Pools      int                `json:"pools"`
	Live       int                `json:"live"`
	MaxLive    int                `json:"max-live"`
	Idle       int                `json:"idle"`
	MaxIdle    int                `json:"max-idle"`
	Streams    int64              `json:"streams"`
	MaxStreams int64              `json:"max-streams"`
	Guard      session.GuardStats `json:"guard"`
	Share      session.ShareStats `json:"share"`
}

func getMemSnapshot(w http.ResponseWriter, r *http.Request) {
	live, maxLive := session.GlobalLiveStats()
	idle, maxIdle := session.GlobalIdleStats()
	streams, maxStreams, _ := session.StreamStats()

	render.JSON(w, r, memSnapshot{
		MemGuard: memguard.Snapshot(),
		Nat:      nat.Snapshot(),
		TCP:      connlimit.Snapshot(),
		Lfexp: lfexpSnapshot{
			Pools:      session.PoolCount(),
			Live:       live,
			MaxLive:    maxLive,
			Idle:       idle,
			MaxIdle:    maxIdle,
			Streams:    streams,
			MaxStreams: maxStreams,
			Guard:      session.GuardStatus(),
			Share:      session.ShareStatus(),
		},
	})
}
