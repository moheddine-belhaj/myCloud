package deployapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/moheddine-belhaj/mycloud/backend/internal/identity"
)

// heartbeat is how often an idle events stream gets a comment line, so Traefik, Cloudflare and the
// browser keep the connection open.
var heartbeat = 15 * time.Second

// events streams an app's phases as Server-Sent Events: the phases recorded for its latest
// revision, then live ones from the deployer, each change once. ?until=final closes the stream
// after running, failed or deleted (for curl and tests); otherwise it stays open until the client
// leaves, and the browser's EventSource reconnects by itself. See README.md.
func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !appNameRe.MatchString(name) {
		h.fail(w, r, ErrNotFound)
		return
	}
	until := r.URL.Query().Get("until")
	if until != "" && until != "final" {
		writeError(w, http.StatusBadRequest, "invalid_query", `until must be "final" or absent`)
		return
	}
	who, _ := identity.FromContext(r.Context())
	app, revision, history, err := h.svc.Phases(r.Context(), who, name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	last := ""
	emit := func(ev PhaseEvent) (bool, error) {
		key := ev.Phase + "|" + ev.Message
		if key == last {
			return false, nil
		}
		last = key
		raw, _ := json.Marshal(ev)
		if _, err := fmt.Fprintf(w, "event: phase\ndata: %s\n\n", raw); err != nil {
			return true, err
		}
		return until == "final" && isFinal(ev.Phase), rc.Flush()
	}
	for _, ev := range history {
		if done, err := emit(ev); done || err != nil {
			return
		}
	}
	if err := rc.Flush(); err != nil {
		return
	}

	h.svc.metrics.streams.Inc()
	defer h.svc.metrics.streams.Dec()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	live := make(chan PhaseEvent)
	go h.svc.watchApp(ctx, app.OwnerName, app.Name, revision, func(ev PhaseEvent) {
		select {
		case live <- ev:
		case <-ctx.Done():
		}
	})
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case ev := <-live:
			if done, err := emit(ev); done || err != nil {
				return
			}
		case <-tick.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}
