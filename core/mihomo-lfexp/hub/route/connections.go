package route

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"

	"github.com/metacubex/chi"
	"github.com/metacubex/chi/render"
	"github.com/metacubex/http"
)

func connectionRouter() http.Handler {
	r := chi.NewRouter()
	r.Get("/", getConnections)
	r.Delete("/", closeConnections)
	r.Delete("/{id}", closeConnection)
	return r
}

func getConnections(w http.ResponseWriter, r *http.Request) {
	if !(r.Header.Get("Upgrade") == "websocket") {
		snapshot := statistic.DefaultManager.Snapshot()
		render.JSON(w, r, snapshot)
		return
	}

	conn, _, err := wsUpgrade(r, w)
	if err != nil {
		return
	}

	intervalStr := r.URL.Query().Get("interval")
	interval := 1000
	if intervalStr != "" {
		t, err := strconv.Atoi(intervalStr)
		if err != nil {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, ErrBadRequest)
			return
		}

		interval = t
	}

	buf := &bytes.Buffer{}
	sendSnapshot := func() error {
		buf.Reset()
		snapshot := statistic.DefaultManager.Snapshot()
		if err := json.NewEncoder(buf).Encode(snapshot); err != nil {
			return err
		}

		return wsWriteServerText(conn, buf.Bytes())
	}

	if err := sendSnapshot(); err != nil {
		return
	}

	tick := time.NewTicker(time.Millisecond * time.Duration(interval))
	defer tick.Stop()
	for range tick.C {
		if err := sendSnapshot(); err != nil {
			break
		}
	}
}

func closeConnection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if c := statistic.DefaultManager.Get(id); c != nil {
		_ = c.Close()
	}
	render.NoContent(w, r)
}

// closeConnections closes tracked connections. Without a query parameter it
// closes every connection (upstream behaviour); with ?group=NAME it closes only
// the connections that belong to that policy group.
//
// The router uses the group form: switching a node inside one policy group must
// not tear down traffic that is flowing through other groups, and it must never
// touch direct connections.
func closeConnections(w http.ResponseWriter, r *http.Request) {
	group := strings.TrimSpace(r.URL.Query().Get("group"))
	closed := 0
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		if group != "" && !chainMatchesGroup(c.Chains(), group) {
			return true
		}
		if err := c.Close(); err == nil {
			closed++
		}
		return true
	})
	render.JSON(w, r, closeConnectionsResponse{Closed: closed, Group: group})
}

type closeConnectionsResponse struct {
	Closed int    `json:"closed"`
	Group  string `json:"group,omitempty"`
}

// chainMatchesGroup reports whether a connection belongs to the named policy
// group.
//
// Chain order is fixed by adapter/outboundgroup.Selector.DialContext: the leaf
// dials first (NewConn records the node name at index 0) and then every group
// appends itself from the inside out. So chain = [node, inner group, ...,
// outermost group]. Index 0 is skipped so a group that happens to share a node's
// name cannot match by accident, and every remaining level is checked so nested
// groups hit regardless of which level is the outermost one.
//
// Direct traffic (DIRECT, a direct member of a rule-set group, DNS lookups) has
// a single-element chain and therefore never matches a group name.
func chainMatchesGroup(chain C.Chain, group string) bool {
	if group == "" || len(chain) < 2 {
		return false
	}
	for _, name := range chain[1:] {
		if name == group {
			return true
		}
	}
	return false
}
