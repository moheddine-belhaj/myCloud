package deployer

import (
	"encoding/json"
	"testing"
	"time"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
)

// app builds an Application as the API server returns it.
func app(name, revision, sync, health, op string) *appObj {
	raw := `{"metadata":{"name":"` + name + `","annotations":{"mycloud.dev/revision":"` + revision + `"}},
		"status":{"sync":{"status":"` + sync + `"},"health":{"status":"` + health + `"}`
	if op != "" {
		raw += `,"operationState":{"phase":"` + op + `","message":"one or more objects failed to apply: secret quota"}`
	}
	raw += `}}`
	var a appObj
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		panic(err)
	}
	return &a
}

// pod builds a web pod of a revision from its status JSON.
func pod(name, revision string, age time.Duration, status string) *podObj {
	raw := `{"metadata":{"name":"` + name + `","annotations":{"mycloud.dev/revision":"` + revision + `"},
		"creationTimestamp":"` + time.Now().Add(-age).UTC().Format(time.RFC3339) + `"},"status":` + status + `}`
	var p podObj
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		panic(err)
	}
	return &p
}

const (
	buildRunning   = `{"initContainerStatuses":[{"name":"build","state":{"running":{}}}],"containerStatuses":[{"name":"web","state":{"waiting":{"reason":"PodInitializing"}}}]}`
	buildFailed    = `{"initContainerStatuses":[{"name":"build","restartCount":2,"state":{"waiting":{"reason":"CrashLoopBackOff"}},"lastState":{"terminated":{"exitCode":1,"reason":"Error"}}}]}`
	buildDone      = `{"initContainerStatuses":[{"name":"build","state":{"terminated":{"exitCode":0,"reason":"Completed"}}}]`
	webStarting    = buildDone + `,"containerStatuses":[{"name":"web","ready":false,"state":{"running":{}}}]}`
	webReady       = buildDone + `,"containerStatuses":[{"name":"web","ready":true,"state":{"running":{}}}]}`
	webCrash       = buildDone + `,"containerStatuses":[{"name":"web","restartCount":3,"state":{"waiting":{"reason":"CrashLoopBackOff"}},"lastState":{"terminated":{"exitCode":1}}}]}`
	webOOM         = buildDone + `,"containerStatuses":[{"name":"web","restartCount":1,"state":{"running":{}},"lastState":{"terminated":{"exitCode":137,"reason":"OOMKilled"}}}]}`
	webNoSecret    = buildDone + `,"containerStatuses":[{"name":"web","state":{"waiting":{"reason":"CreateContainerConfigError"}}}]}`
	unschedulable  = `{"conditions":[{"type":"PodScheduled","status":"False","reason":"Unschedulable"}]}`
	notInitialised = `{}`
)

// TestPhase walks the rule from top to bottom.
func TestPhase(t *testing.T) {
	const B, A = "base-dev-mohedine-demo", "app-dev-mohedine-demo"
	cases := []struct {
		name    string
		apps    []*appObj
		pods    []*podObj
		visible bool
		phase   deployerv1.Phase
		msg     string
	}{
		{"nothing", nil, nil, true, deployerv1.Phase_PHASE_DELETED, "not deployed"},
		{"base only", []*appObj{app(B, "", "Synced", "Healthy", "")}, nil, true, deployerv1.Phase_PHASE_PENDING, "creating the app"},
		{"sync failed", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "OutOfSync", "Missing", "Failed")}, nil, true, deployerv1.Phase_PHASE_FAILED, "the platform could not apply this revision"},
		{"base not synced", []*appObj{app(B, "", "OutOfSync", "Missing", "Running"), app(A, "2", "OutOfSync", "Missing", "Running")}, nil, true, deployerv1.Phase_PHASE_PENDING, "preparing the namespace"},
		{"no pod yet", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, nil, true, deployerv1.Phase_PHASE_PENDING, "waiting for the pod"},
		{"only the old revision's pod", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Healthy", "")}, []*podObj{pod("web-1", "1", time.Hour, webReady)}, true, deployerv1.Phase_PHASE_PENDING, "waiting for the pod"},
		{"unschedulable", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, []*podObj{pod("web-2", "2", time.Minute, unschedulable)}, true, deployerv1.Phase_PHASE_PENDING, "waiting for room in the cluster"},
		{"not initialised", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, []*podObj{pod("web-2", "2", time.Minute, notInitialised)}, true, deployerv1.Phase_PHASE_PENDING, "waiting for the pod"},
		{"building", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, []*podObj{pod("web-2", "2", time.Minute, buildRunning)}, true, deployerv1.Phase_PHASE_BUILDING, "cloning the repo and installing dependencies"},
		{"build failed", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, []*podObj{pod("web-2", "2", time.Minute, buildFailed)}, true, deployerv1.Phase_PHASE_FAILED, "the build exited with code 1, retrying"},
		{"starting", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, []*podObj{pod("web-2", "2", time.Minute, webStarting)}, true, deployerv1.Phase_PHASE_STARTING, "starting"},
		{"waiting for secrets", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, []*podObj{pod("web-2", "2", time.Minute, webNoSecret)}, true, deployerv1.Phase_PHASE_STARTING, "waiting for its secrets"},
		{"running", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Healthy", "")}, []*podObj{pod("web-1", "1", time.Hour, webReady), pod("web-2", "2", time.Minute, webReady)}, true, deployerv1.Phase_PHASE_RUNNING, "running"},
		{"crash loop", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Degraded", "")}, []*podObj{pod("web-2", "2", time.Minute, webCrash)}, true, deployerv1.Phase_PHASE_FAILED, "the app exited with code 1, restarting"},
		{"out of memory", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, []*podObj{pod("web-2", "2", time.Minute, webOOM)}, true, deployerv1.Phase_PHASE_FAILED, "the app ran out of memory, restarting"},
		{"newest pod wins", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Healthy", "")}, []*podObj{pod("web-a", "2", time.Hour, webCrash), pod("web-b", "2", time.Minute, webReady)}, true, deployerv1.Phase_PHASE_RUNNING, "running"},
		{"pods hidden: running", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Healthy", "")}, nil, false, deployerv1.Phase_PHASE_RUNNING, "running"},
		{"pods hidden: progressing", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Progressing", "")}, nil, false, deployerv1.Phase_PHASE_STARTING, "starting"},
		{"pods hidden: degraded", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "Synced", "Degraded", "")}, nil, false, deployerv1.Phase_PHASE_FAILED, "the app is not healthy"},
		{"pods hidden: out of sync", []*appObj{app(B, "", "Synced", "Healthy", ""), app(A, "2", "OutOfSync", "Healthy", "")}, nil, false, deployerv1.Phase_PHASE_PENDING, "waiting for Argo CD"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := &state{baseName: B, appName: A, apps: map[string]*appObj{}, pods: map[string]*podObj{}, podsVisible: c.visible}
			for _, a := range c.apps {
				st.apps[a.Metadata.Name] = a
			}
			for _, p := range c.pods {
				st.pods[p.Metadata.Name] = p
			}
			if phase, msg := st.phase(); phase != c.phase || msg != c.msg {
				t.Fatalf("%v %q, want %v %q", phase, msg, c.phase, c.msg)
			}
		})
	}
}
