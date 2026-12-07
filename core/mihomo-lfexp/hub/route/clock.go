package route

import (
	"encoding/json"

	"github.com/metacubex/mihomo/transport/lfexp/protocol"

	"github.com/metacubex/chi"
	"github.com/metacubex/chi/render"
	"github.com/metacubex/http"
)

// clockRouter 暴露 LFExp 认证时间戳的时钟偏移热调入口。
//
// 路由 App 用多源 HTTP Date 校准后 POST /lfexp/offset {"ms": 1234}，
// 让 Hello 时间戳落在服务端 30 秒窗口内；不改系统时钟。
//
//	GET  /lfexp/offset  -> {"ms": 当前生效值}
//	POST /lfexp/offset  -> {"ms": 实际生效值}
func clockRouter() http.Handler {
	r := chi.NewRouter()
	r.Get("/offset", getClockOffset)
	r.Post("/offset", setClockOffset)
	return r
}

func getClockOffset(w http.ResponseWriter, r *http.Request) {
	render.JSON(w, r, map[string]int64{"ms": protocol.ClockOffsetMs()})
}

func setClockOffset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ms *int64 `json:"ms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Ms == nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"message": "invalid body"})
		return
	}
	render.JSON(w, r, map[string]int64{"ms": protocol.SetClockOffsetMs(*body.Ms)})
}
