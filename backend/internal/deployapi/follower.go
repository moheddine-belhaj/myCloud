package deployapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi/store"
)

// followerLockKey is the Postgres advisory lock that elects the one replica running the follower.
const followerLockKey int64 = 7_351_001

// followInterval is how often the follower looks for new, redeployed and deleted apps;
// leaderRetry how often a replica without the lock tries to take it.
var (
	followInterval = 15 * time.Second
	leaderRetry    = 30 * time.Second
)

// RunFollower records every live app's phase changes in revision_events until ctx ends, so a
// deployment's phase is known without anyone watching. Only the replica holding the advisory lock
// follows; the others wait and take over when it goes away. See README.md.
func (s *Service) RunFollower(ctx context.Context) {
	for ctx.Err() == nil {
		if err := s.leadAndFollow(ctx); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "status follower stopped", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(leaderRetry):
		}
	}
}

// leadAndFollow takes the lock on a dedicated connection and follows while it holds it.
func (s *Service) leadAndFollow(ctx context.Context) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()
	lq := store.New(conn)
	locked, err := lq.TryFollowerLock(ctx, followerLockKey)
	if err != nil || !locked {
		return err
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = lq.FollowerUnlock(unlockCtx, followerLockKey)
	}()
	s.metrics.leader.Set(1)
	defer s.metrics.leader.Set(0)
	slog.InfoContext(ctx, "status follower: this replica follows the apps")

	running := map[uuid.UUID]*followed{}
	defer func() {
		for _, f := range running {
			f.cancel()
		}
		s.metrics.followed.Set(0)
	}()
	tick := time.NewTicker(followInterval)
	defer tick.Stop()
	for {
		if err := s.syncFollowed(ctx, running); err != nil {
			return err
		}
		if err := conn.Ping(ctx); err != nil {
			return fmt.Errorf("lock connection lost: %w", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// followed is one app the follower watches, at one revision.
type followed struct {
	revision int32
	cancel   context.CancelFunc
}

// syncFollowed starts watching new apps and new revisions and stops watching deleted apps.
func (s *Service) syncFollowed(ctx context.Context, running map[uuid.UUID]*followed) error {
	apps, err := s.q.ListFollowedApps(ctx)
	if err != nil {
		return fmt.Errorf("list followed apps: %w", err)
	}
	seen := make(map[uuid.UUID]bool, len(apps))
	for _, a := range apps {
		seen[a.ID] = true
		if f := running[a.ID]; f != nil {
			if f.revision == a.Revision {
				continue
			}
			f.cancel()
		}
		fctx, cancel := context.WithCancel(ctx)
		running[a.ID] = &followed{revision: a.Revision, cancel: cancel}
		go s.watchApp(fctx, a.OwnerName, a.Name, a.Revision, func(ev PhaseEvent) {
			if err := s.record(fctx, a, ev); err != nil && fctx.Err() == nil {
				slog.WarnContext(fctx, "record phase", "owner", a.OwnerName, "app", a.Name, "err", err)
			}
		})
	}
	for id, f := range running {
		if !seen[id] {
			f.cancel()
			delete(running, id)
		}
	}
	s.metrics.followed.Set(float64(len(running)))
	return nil
}

// record stores a phase change of the followed revision; repeats are dropped.
func (s *Service) record(ctx context.Context, a store.ListFollowedAppsRow, ev PhaseEvent) error {
	last, err := s.q.LastPhase(ctx, store.LastPhaseParams{AppID: a.ID, Revision: a.Revision})
	switch {
	case err == nil && last.Phase == ev.Phase && last.Message == ev.Message:
		return nil
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	ranBefore := false
	if ev.Phase == PhaseRunning {
		if ranBefore, err = s.q.HasPhase(ctx, store.HasPhaseParams{AppID: a.ID, Revision: a.Revision, Phase: PhaseRunning}); err != nil {
			return err
		}
	}
	if _, err := s.q.InsertPhase(ctx, store.InsertPhaseParams{AppID: a.ID, Revision: a.Revision, Phase: ev.Phase, Message: ev.Message}); err != nil {
		return err
	}
	s.metrics.changes.WithLabelValues(ev.Phase).Inc()
	if ev.Phase == PhaseRunning && !ranBefore {
		s.metrics.timeToRunning.Observe(time.Since(a.CreatedAt.Time).Seconds())
	}
	slog.InfoContext(ctx, "phase", "owner", a.OwnerName, "app", a.Name, "revision", a.Revision, "phase", ev.Phase, "message", ev.Message)
	return nil
}
