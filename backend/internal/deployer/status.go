package deployer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
	"github.com/moheddine-belhaj/mycloud/backend/internal/kube"
)

// Stream limits: a stream ends after maxStream (the client reconnects); while the pods can't be
// read it lists again every podPoll; after an error it waits up to maxBackoff.
var (
	maxStream  = 30 * time.Minute
	podPoll    = 15 * time.Second
	maxBackoff = 30 * time.Second
)

// errClientGone ends a stream whose client stopped reading.
var errClientGone = errors.New("client gone")

// WatchStatus streams the app's phase: the current one at once, then every change, until the
// client cancels or maxStream passes. It lists the two Applications and the web pods, then
// watches both, and lists again whenever a watch ends. See README.md.
func (s *Server) WatchStatus(req *deployerv1.WatchStatusRequest, stream deployerv1.DeployerService_WatchStatusServer) error {
	if err := checkRef(req.GetApp()); err != nil {
		return err
	}
	if s.kube == nil {
		return status.Error(codes.FailedPrecondition, "no Kubernetes access: the deployer is not running in a pod")
	}
	ctx, cancel := context.WithTimeout(stream.Context(), maxStream)
	defer cancel()
	user, name := req.GetApp().GetUser(), req.GetApp().GetApp()
	baseName, appName := appNames(user, name, s.cfg.Env)
	w := &follower{
		kube:     s.kube,
		appsPath: "/apis/argoproj.io/v1alpha1/namespaces/" + s.cfg.ArgoNamespace + "/applications",
		appsSel: ManagedByLabel + "=" + ManagedBy + ",mycloud.dev/tenant-user=" + user + ",mycloud.dev/tenant-app=" + name +
			",mycloud.dev/tenant-env=" + deployspec.EnvLabel(s.cfg.Env),
		podsPath: "/api/v1/namespaces/" + deployspec.Namespace(user, name, s.cfg.Env) + "/pods",
		st:       &state{baseName: baseName, appName: appName},
		stream:   stream,
	}
	backoff := time.Second
	for {
		err := w.followOnce(ctx)
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, errClientGone):
			return nil
		case err == nil || errors.Is(err, kube.ErrGone):
			backoff = time.Second
			continue
		}
		slog.WarnContext(ctx, "watch status: list and watch again", "user", user, "app", name, "err", err, "in", backoff)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, maxBackoff)
	}
}

// follower is one WatchStatus stream.
type follower struct {
	kube                        Kube
	appsPath, appsSel, podsPath string
	st                          *state
	stream                      deployerv1.DeployerService_WatchStatusServer
	last                        string
}

// followOnce lists, sends the phase, then applies watch events until a watch ends.
func (w *follower) followOnce(ctx context.Context) error {
	items, appsRV, err := w.kube.List(ctx, w.appsPath, w.appsSel)
	if err != nil {
		return err
	}
	w.st.apps = map[string]*appObj{}
	for _, raw := range items {
		w.putApp(raw)
	}
	pods, podsRV, err := w.kube.List(ctx, w.podsPath, podSelector)
	var se *kube.StatusError
	switch {
	case err == nil:
		w.st.podsVisible = true
	case errors.As(err, &se) && (se.Code == http.StatusForbidden || se.Code == http.StatusNotFound):
		w.st.podsVisible = false
	default:
		return err
	}
	w.st.pods = map[string]*podObj{}
	for _, raw := range pods {
		w.putPod(raw)
	}
	if err := w.send(); err != nil {
		return err
	}

	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	events := make(chan func(), 32)
	done := make(chan error, 2)
	forward := func(apply func(kube.Event)) func(kube.Event) error {
		return func(ev kube.Event) error {
			select {
			case events <- func() { apply(ev) }:
				return nil
			case <-wctx.Done():
				return wctx.Err()
			}
		}
	}
	go func() { done <- w.kube.Watch(wctx, w.appsPath, w.appsSel, appsRV, forward(w.onApp)) }()
	var poll <-chan time.Time
	if w.st.podsVisible {
		go func() { done <- w.kube.Watch(wctx, w.podsPath, podSelector, podsRV, forward(w.onPod)) }()
	} else {
		t := time.NewTimer(podPoll)
		defer t.Stop()
		poll = t.C
	}
	for {
		select {
		case apply := <-events:
			apply()
			if err := w.send(); err != nil {
				return err
			}
		case err := <-done:
			return err
		case <-poll:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// podSelector picks the app's web pods (tenant-app's selector label).
const podSelector = "mycloud.dev/component=web"

// send sends the phase when it or its message changed.
func (w *follower) send() error {
	phase, msg := w.st.phase()
	key := phase.String() + "|" + msg
	if key == w.last {
		return nil
	}
	if err := w.stream.Send(&deployerv1.WatchStatusResponse{Phase: phase, Message: msg, Time: timestamppb.Now()}); err != nil {
		return errClientGone
	}
	w.last = key
	return nil
}

// onApp applies one Application event.
func (w *follower) onApp(ev kube.Event) {
	switch ev.Type {
	case "ADDED", "MODIFIED":
		w.putApp(ev.Object)
	case "DELETED":
		var a appObj
		if json.Unmarshal(ev.Object, &a) == nil {
			delete(w.st.apps, a.Metadata.Name)
		}
	}
}

// onPod applies one pod event.
func (w *follower) onPod(ev kube.Event) {
	switch ev.Type {
	case "ADDED", "MODIFIED":
		w.putPod(ev.Object)
	case "DELETED":
		var p podObj
		if json.Unmarshal(ev.Object, &p) == nil {
			delete(w.st.pods, p.Metadata.Name)
		}
	}
}

// putApp stores one of the two Applications; others matching the labels are ignored.
func (w *follower) putApp(raw json.RawMessage) {
	var a appObj
	if json.Unmarshal(raw, &a) == nil && (a.Metadata.Name == w.st.baseName || a.Metadata.Name == w.st.appName) {
		w.st.apps[a.Metadata.Name] = &a
	}
}

// putPod stores one web pod.
func (w *follower) putPod(raw json.RawMessage) {
	var p podObj
	if json.Unmarshal(raw, &p) == nil && p.Metadata.Name != "" {
		w.st.pods[p.Metadata.Name] = &p
	}
}
