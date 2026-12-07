package route

import (
	"strconv"

	"github.com/metacubex/mihomo/component/nat"
	"github.com/metacubex/mihomo/tunnel"

	"github.com/metacubex/chi"
	"github.com/metacubex/chi/render"
	"github.com/metacubex/http"
)

func natRouter() http.Handler {
	r := chi.NewRouter()
	r.Get("/", getNatStats)
	return r
}

type natSnapshot struct {
	Stats    nat.Stats          `json:"stats"`
	TopHosts []nat.HostSessions `json:"top-hosts"`
}

// getNatStats 返回 NAT 会话容量契约的运行时快照与「会话数最多的设备」，
// 供路由器侧排查「哪台设备在刷会话」。
// 参数 top=N 控制设备条数（默认 10，0 = 全部）。
func getNatStats(w http.ResponseWriter, r *http.Request) {
	table, ok := tunnel.NatTable().(*nat.Table)
	if !ok {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, ErrBadRequest)
		return
	}

	top := 10
	if query := r.URL.Query().Get("top"); query != "" {
		if parsed, err := strconv.Atoi(query); err == nil {
			top = parsed
		}
	}

	render.JSON(w, r, natSnapshot{
		Stats:    table.Stats(),
		TopHosts: table.TopHosts(top),
	})
}
