package deployer

import (
	"fmt"
	"time"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
)

// appObj is the part of an Argo CD Application the phase needs.
type appObj struct {
	Metadata struct {
		Name        string            `json:"name"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Status struct {
		Health struct {
			Status string `json:"status"`
		} `json:"health"`
		Sync struct {
			Status string `json:"status"`
		} `json:"sync"`
		OperationState *struct {
			Phase   string `json:"phase"`
			Message string `json:"message"`
		} `json:"operationState"`
	} `json:"status"`
}

// podObj is the part of a pod the phase needs.
type podObj struct {
	Metadata struct {
		Name              string            `json:"name"`
		Annotations       map[string]string `json:"annotations"`
		CreationTimestamp time.Time         `json:"creationTimestamp"`
		DeletionTimestamp *time.Time        `json:"deletionTimestamp"`
	} `json:"metadata"`
	Status struct {
		Conditions []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"conditions"`
		InitContainerStatuses []containerStatus `json:"initContainerStatuses"`
		ContainerStatuses     []containerStatus `json:"containerStatuses"`
	} `json:"status"`
}

// containerStatus is one container's state in a pod.
type containerStatus struct {
	Name         string         `json:"name"`
	Ready        bool           `json:"ready"`
	RestartCount int            `json:"restartCount"`
	State        containerState `json:"state"`
	LastState    containerState `json:"lastState"`
}

// containerState is waiting, running or terminated.
type containerState struct {
	Waiting *struct {
		Reason string `json:"reason"`
	} `json:"waiting"`
	Running    *struct{} `json:"running"`
	Terminated *struct {
		ExitCode int    `json:"exitCode"`
		Reason   string `json:"reason"`
	} `json:"terminated"`
}

// state is what one WatchStatus stream knows about an app: its Applications and its web pods.
type state struct {
	baseName, appName string
	apps              map[string]*appObj
	pods              map[string]*podObj
	podsVisible       bool
	seenApp           bool
}

// phase turns the state into the phase the canvas shows, with a short message safe for the user.
// The order of the checks is the rule; README.md has the table.
func (st *state) phase() (deployerv1.Phase, string) {
	base, app := st.apps[st.baseName], st.apps[st.appName]
	if base == nil && app == nil {
		return deployerv1.Phase_PHASE_DELETED, "not deployed"
	}
	for _, a := range []*appObj{base, app} {
		if a != nil && a.Status.OperationState != nil && (a.Status.OperationState.Phase == "Failed" || a.Status.OperationState.Phase == "Error") {
			return deployerv1.Phase_PHASE_FAILED, "the platform could not apply this revision"
		}
	}
	if app == nil {
		if st.seenApp {
			return deployerv1.Phase_PHASE_PENDING, "deleting"
		}
		return deployerv1.Phase_PHASE_PENDING, "creating the app"
	}
	st.seenApp = true
	if !st.podsVisible {
		return argoPhase(app)
	}
	pod := st.currentPod(app.Metadata.Annotations["mycloud.dev/revision"])
	if pod == nil {
		if base == nil || base.Status.Sync.Status != "Synced" {
			return deployerv1.Phase_PHASE_PENDING, "preparing the namespace"
		}
		return deployerv1.Phase_PHASE_PENDING, "waiting for the pod"
	}
	return podPhase(pod)
}

// currentPod is the newest web pod of this revision that isn't being deleted.
func (st *state) currentPod(revision string) *podObj {
	var best *podObj
	for _, p := range st.pods {
		if p.Metadata.DeletionTimestamp != nil || p.Metadata.Annotations["mycloud.dev/revision"] != revision {
			continue
		}
		if best == nil || p.Metadata.CreationTimestamp.After(best.Metadata.CreationTimestamp) {
			best = p
		}
	}
	return best
}

// podPhase reads the build init container, then the web container.
func podPhase(p *podObj) (deployerv1.Phase, string) {
	for _, c := range p.Status.Conditions {
		if c.Type == "PodScheduled" && c.Status == "False" {
			return deployerv1.Phase_PHASE_PENDING, "waiting for room in the cluster"
		}
	}
	build := find(p.Status.InitContainerStatuses, "build")
	if build == nil {
		return deployerv1.Phase_PHASE_PENDING, "waiting for the pod"
	}
	if t := build.State.Terminated; t == nil || t.ExitCode != 0 {
		if msg, failed := crashed(build, "the build"); failed {
			return deployerv1.Phase_PHASE_FAILED, msg + ", retrying"
		}
		return deployerv1.Phase_PHASE_BUILDING, "cloning the repo and installing dependencies"
	}
	web := find(p.Status.ContainerStatuses, "web")
	switch {
	case web == nil:
		return deployerv1.Phase_PHASE_STARTING, "starting"
	case web.Ready:
		return deployerv1.Phase_PHASE_RUNNING, "running"
	case web.State.Waiting != nil && web.State.Waiting.Reason == "CreateContainerConfigError":
		return deployerv1.Phase_PHASE_STARTING, "waiting for its secrets"
	}
	if msg, failed := crashed(web, "the app"); failed {
		return deployerv1.Phase_PHASE_FAILED, msg + ", restarting"
	}
	return deployerv1.Phase_PHASE_STARTING, "starting"
}

// crashed reports a container that failed and is being restarted, with why.
func crashed(c *containerStatus, what string) (string, bool) {
	t := c.State.Terminated
	if t == nil || t.ExitCode == 0 {
		t = c.LastState.Terminated
	}
	if t == nil || t.ExitCode == 0 {
		if c.State.Waiting != nil && (c.State.Waiting.Reason == "ErrImagePull" || c.State.Waiting.Reason == "ImagePullBackOff") {
			return what + " image could not be pulled", true
		}
		return "", false
	}
	if t.Reason == "OOMKilled" {
		return what + " ran out of memory", true
	}
	return fmt.Sprintf("%s exited with code %d", what, t.ExitCode), true
}

// argoPhase is the fallback when the pods can't be read (a tenant from chart release < 1.1.0).
func argoPhase(app *appObj) (deployerv1.Phase, string) {
	switch {
	case app.Status.Sync.Status == "Synced" && app.Status.Health.Status == "Healthy":
		return deployerv1.Phase_PHASE_RUNNING, "running"
	case app.Status.Health.Status == "Degraded":
		return deployerv1.Phase_PHASE_FAILED, "the app is not healthy"
	case app.Status.Health.Status == "Progressing":
		return deployerv1.Phase_PHASE_STARTING, "starting"
	}
	return deployerv1.Phase_PHASE_PENDING, "waiting for Argo CD"
}

// find returns the status of the container called name.
func find(list []containerStatus, name string) *containerStatus {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}
