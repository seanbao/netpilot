package route

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"

	"github.com/metacubex/chi"
	"github.com/metacubex/chi/render"
	"github.com/metacubex/http"
)

func connectionRouter() http.Handler {
	r := chi.NewRouter()
	r.Get("/", getConnections)
	r.Delete("/", closeAllConnections)
	r.Delete("/{id}", closeConnection)
	return r
}

func getConnections(w http.ResponseWriter, r *http.Request) {
	if !(r.Header.Get("Upgrade") == "websocket") {
		snapshot := statistic.DefaultManager.Snapshot()
		render.JSON(w, r, snapshot)
		return
	}

	intervalStr := r.URL.Query().Get("interval")
	interval := time.Second
	if intervalStr != "" {
		ms, err := strconv.ParseInt(intervalStr, 10, 64)
		if err != nil || ms <= 0 || ms > (1<<63-1)/int64(time.Millisecond) {
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, ErrBadRequest)
			return
		}

		interval = time.Duration(ms) * time.Millisecond
	}

	conn, _, err := wsUpgrade(r, w)
	if err != nil {
		return
	}
	defer conn.Close()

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

	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if err := sendSnapshot(); err != nil {
				return
			}
		}
	}
}

func closeConnection(w http.ResponseWriter, r *http.Request) {
	c := statistic.DefaultManager.Get(chi.URLParam(r, "id"))
	if c == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, ErrNotFound)
		return
	}
	if err := c.Close(); err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, newError("Could not close connection"))
		return
	}
	render.NoContent(w, r)
}

func closeAllConnections(w http.ResponseWriter, r *http.Request) {
	_, failed, pending := statistic.CloseTrackers(statistic.DefaultManager.ActiveTrackers()).Wait(2500 * time.Millisecond)
	if pending > 0 {
		render.Status(r, http.StatusAccepted)
		render.JSON(w, r, render.M{"pending": pending, "failed": failed})
		return
	}
	if failed > 0 {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, newError(fmt.Sprintf("Could not close %d connections", failed)))
		return
	}
	render.NoContent(w, r)
}
