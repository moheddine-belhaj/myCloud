package deployapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi/store"
	"github.com/moheddine-belhaj/mycloud/backend/internal/identity"
)

// Phases as stored and sent: the deployer's enum, lower case, without PHASE_.
const (
	PhasePending  = "pending"
	PhaseBuilding = "building"
	PhaseStarting = "starting"
	PhaseRunning  = "running"
	PhaseFailed   = "failed"
	PhaseDeleted  = "deleted"
)

// phases lists them all, to pre-create metric series.
var phases = []string{PhasePending, PhaseBuilding, PhaseStarting, PhaseRunning, PhaseFailed, PhaseDeleted}

// Reconnects to the deployer wait 1 s, doubling up to maxWatchBackoff.
var maxWatchBackoff = 30 * time.Second

// PhaseEvent is one phase of a revision, as the events endpoint sends it.
type PhaseEvent struct {
	Phase    string    `json:"phase"`
	Message  string    `json:"message"`
	Revision int32     `json:"revision"`
	Time     time.Time `json:"time"`
}

// phaseName turns PHASE_BUILDING into "building"; PHASE_UNSPECIFIED into "".
func phaseName(p deployerv1.Phase) string {
	if p == deployerv1.Phase_PHASE_UNSPECIFIED {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(p.String(), "PHASE_"))
}

// isFinal reports the phases after which ?until=final closes the stream.
func isFinal(phase string) bool {
	return phase == PhaseRunning || phase == PhaseFailed || phase == PhaseDeleted
}

// StatusMetrics are deploy-api's live-status metrics; NewStatusMetrics(nil) for tests.
type StatusMetrics struct {
	streams       prometheus.Gauge
	changes       *prometheus.CounterVec
	timeToRunning prometheus.Histogram
	leader        prometheus.Gauge
	followed      prometheus.Gauge
}

// NewStatusMetrics creates the metrics and registers them on reg when it isn't nil.
func NewStatusMetrics(reg prometheus.Registerer) *StatusMetrics {
	m := &StatusMetrics{
		streams: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "mycloud_deploy_api_status_streams",
			Help: "Open events streams (Server-Sent Events) to browsers.",
		}),
		changes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mycloud_deploy_api_phase_changes_total",
			Help: "Phase changes recorded by the status follower, by new phase.",
		}, []string{"phase"}),
		timeToRunning: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "mycloud_deploy_api_time_to_running_seconds",
			Help:    "From a revision's deploy to its first running phase.",
			Buckets: []float64{30, 60, 90, 120, 180, 300, 600, 900},
		}),
		leader: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "mycloud_deploy_api_status_follower_leader",
			Help: "1 on the deploy-api replica that runs the status follower.",
		}),
		followed: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "mycloud_deploy_api_followed_apps",
			Help: "Apps the status follower watches.",
		}),
	}
	for _, p := range phases {
		m.changes.WithLabelValues(p)
	}
	if reg != nil {
		reg.MustRegister(m.streams, m.changes, m.timeToRunning, m.leader, m.followed)
	}
	return m
}

// Phases returns the app's latest revision and the phases recorded for it, for the events endpoint.
func (s *Service) Phases(ctx context.Context, who identity.Identity, name string) (store.App, int32, []PhaseEvent, error) {
	owner, err := ownerID(who)
	if err != nil {
		return store.App{}, 0, nil, err
	}
	app, err := s.q.GetLiveApp(ctx, store.GetLiveAppParams{OwnerID: owner, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.App{}, 0, nil, ErrNotFound
	}
	if err != nil {
		return store.App{}, 0, nil, fmt.Errorf("get app: %w", err)
	}
	revs, err := s.q.ListRevisions(ctx, app.ID)
	if err != nil || len(revs) == 0 {
		return store.App{}, 0, nil, fmt.Errorf("list revisions: %w", err)
	}
	rows, err := s.q.ListPhases(ctx, store.ListPhasesParams{AppID: app.ID, Revision: revs[0].Revision})
	if err != nil {
		return store.App{}, 0, nil, fmt.Errorf("list phases: %w", err)
	}
	out := make([]PhaseEvent, 0, len(rows))
	for _, r := range rows {
		out = append(out, PhaseEvent{Phase: r.Phase, Message: r.Message, Revision: revs[0].Revision, Time: r.At.Time})
	}
	return app, revs[0].Revision, out, nil
}

// watchApp passes the app's phases from the deployer's WatchStatus to fn until ctx ends. A stream
// that ends (the deployer closes it after 30 minutes, or restarts) is opened again with backoff.
func (s *Service) watchApp(ctx context.Context, owner, name string, revision int32, fn func(PhaseEvent)) {
	backoff := time.Second
	for ctx.Err() == nil {
		stream, err := s.deployer.WatchStatus(ctx, &deployerv1.WatchStatusRequest{App: &deployerv1.AppRef{User: owner, App: name}})
		for err == nil {
			var msg *deployerv1.WatchStatusResponse
			if msg, err = stream.Recv(); err == nil {
				backoff = time.Second
				if p := phaseName(msg.GetPhase()); p != "" {
					fn(PhaseEvent{Phase: p, Message: msg.GetMessage(), Revision: revision, Time: msg.GetTime().AsTime()})
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		if !errors.Is(err, io.EOF) && status.Code(err) != codes.Canceled {
			slog.WarnContext(ctx, "watch status: reconnecting", "owner", owner, "app", name, "err", err, "in", backoff)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, maxWatchBackoff)
	}
}
