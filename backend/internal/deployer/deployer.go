// Package deployer implements the gRPC DeployerService (proto/mycloud/deployer/v1). Every request
// is validated in full (InvalidArgument with field violations); Apply and Delete then write or
// remove the tenant's two Argo CD Applications (M7 PR 4a). Secrets arrive in PR 4b and
// WatchStatus in PR 5. See README.md.
package deployer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
	"github.com/moheddine-belhaj/mycloud/backend/internal/kube"
)

// maxSecretValue caps one secret value; Vault and env vars don't need more.
const maxSecretValue = 4096

// Kube is the part of the Kubernetes API the deployer uses; *kube.Client in a pod, a fake in tests.
type Kube interface {
	Apply(ctx context.Context, path string, obj any, fieldManager string) error
	Delete(ctx context.Context, path string) error
}

// Server is the DeployerService. The embedded Unimplemented server answers methods added to the
// proto later until they are written here.
type Server struct {
	deployerv1.UnimplementedDeployerServiceServer
	cfg  Config
	kube Kube
}

// New returns the service for cfg. With a nil kube (outside a cluster) requests are still
// validated, then answered with FailedPrecondition.
func New(cfg Config, kube Kube) *Server {
	return &Server{cfg: cfg, kube: kube}
}

// Apply validates the request and server-side applies the tenant's Applications: base first
// (namespace, quota, policies), then the app, which Argo CD retries until base has synced.
func (s *Server) Apply(ctx context.Context, req *deployerv1.ApplyRequest) (*deployerv1.ApplyResponse, error) {
	rel, err := CheckApply(req, s.cfg.Env)
	if err != nil {
		return nil, err
	}
	if len(rel.Secrets) > 0 || len(req.GetSecrets()) > 0 {
		return nil, status.Error(codes.Unimplemented, "secrets: validated, storing them in Vault arrives in M7 PR 4b")
	}
	if s.kube == nil {
		return nil, status.Error(codes.FailedPrecondition, "no Kubernetes access: the deployer is not running in a pod")
	}
	base, app := s.cfg.applications(rel)
	for _, obj := range []map[string]any{base, app} {
		name := obj["metadata"].(map[string]any)["name"].(string)
		if err := s.kube.Apply(ctx, s.cfg.applicationPath(name), obj, FieldManager); err != nil {
			return nil, kubeError("apply Application "+name, err)
		}
	}
	user, name := rel.App.User, rel.App.App
	resp := &deployerv1.ApplyResponse{Namespace: deployspec.Namespace(user, name, s.cfg.Env), Revision: rel.App.Revision}
	if rel.App.Public {
		resp.Url = "https://" + deployspec.Host(user, name, s.cfg.Env)
	}
	slog.InfoContext(ctx, "applied", "user", user, "app", name, "env", s.cfg.Env, "revision", resp.Revision, "namespace", resp.Namespace)
	return resp, nil
}

// Delete validates the app reference and deletes the app Application, then base. Argo CD's
// finalizer removes what they created, the namespace last. Deleting a missing app succeeds.
func (s *Server) Delete(ctx context.Context, req *deployerv1.DeleteRequest) (*deployerv1.DeleteResponse, error) {
	if err := checkRef(req.GetApp()); err != nil {
		return nil, err
	}
	if s.kube == nil {
		return nil, status.Error(codes.FailedPrecondition, "no Kubernetes access: the deployer is not running in a pod")
	}
	user, name := req.GetApp().GetUser(), req.GetApp().GetApp()
	baseName, appName := appNames(user, name, s.cfg.Env)
	for _, n := range []string{appName, baseName} {
		if err := s.kube.Delete(ctx, s.cfg.applicationPath(n)); err != nil {
			return nil, kubeError("delete Application "+n, err)
		}
	}
	slog.InfoContext(ctx, "deleted", "user", user, "app", name, "env", s.cfg.Env)
	return &deployerv1.DeleteResponse{}, nil
}

// WatchStatus validates the app reference; streaming comes in PR 5.
func (s *Server) WatchStatus(req *deployerv1.WatchStatusRequest, _ deployerv1.DeployerService_WatchStatusServer) error {
	if err := checkRef(req.GetApp()); err != nil {
		return err
	}
	return status.Error(codes.Unimplemented, "WatchStatus: validated, streaming arrives in M7 PR 5")
}

// kubeError maps a Kubernetes API failure onto a gRPC code deploy-api can act on: Unavailable is
// worth retrying, PermissionDenied means RBAC or the admission policy refused the object.
func kubeError(what string, err error) error {
	var se *kube.StatusError
	if !errors.As(err, &se) {
		return status.Errorf(codes.Unavailable, "%s: %v", what, err)
	}
	code := codes.Internal
	switch {
	case se.Code == http.StatusForbidden || se.Code == http.StatusUnauthorized:
		code = codes.PermissionDenied
	case se.Code == http.StatusConflict:
		code = codes.Aborted
	case se.Code == http.StatusNotFound:
		code = codes.FailedPrecondition
	case se.Code == http.StatusTooManyRequests || se.Code >= 500:
		code = codes.Unavailable
	}
	return status.Errorf(code, "%s: %s", what, se.Error())
}

// CheckApply validates a whole Apply request and returns the chart values it becomes in env. The
// deployer never trusts deploy-api: the spec is parsed and rendered again here.
func CheckApply(req *deployerv1.ApplyRequest, env string) (*deployspec.Release, error) {
	var v []*errdetails.BadRequest_FieldViolation
	user, app := req.GetApp().GetUser(), req.GetApp().GetApp()
	v = append(v, violations("app.", deployspec.CheckOwner(user, app))...)
	spec, err := deployspec.Parse(req.GetSpecJson())
	v = append(v, violations("spec_json.", err)...)
	var rel *deployspec.Release
	if spec != nil {
		if spec.Name != app {
			v = append(v, violation("spec_json.name", fmt.Sprintf("must equal app.app %q", app)))
		}
		rel, err = deployspec.Render(spec, user, env, req.GetRevision())
		if err != nil {
			v = append(v, renderViolations(err)...)
		}
		v = append(v, secretViolations(spec, req.GetSecrets())...)
	}
	if len(v) > 0 {
		return nil, invalid(v)
	}
	return rel, nil
}

// checkRef validates the app reference of Delete and WatchStatus.
func checkRef(ref *deployerv1.AppRef) error {
	if v := violations("app.", deployspec.CheckOwner(ref.GetUser(), ref.GetApp())); len(v) > 0 {
		return invalid(v)
	}
	return nil
}

// secretViolations allows only names the spec lists, each with a non-empty, bounded value.
// Error messages name the secret, never its value.
func secretViolations(spec *deployspec.Spec, secrets map[string]string) []*errdetails.BadRequest_FieldViolation {
	declared := map[string]bool{}
	for _, name := range spec.Node().Secrets {
		declared[name] = true
	}
	var v []*errdetails.BadRequest_FieldViolation
	names := make([]string, 0, len(secrets))
	for name := range secrets {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		value := secrets[name]
		switch {
		case !declared[name]:
			v = append(v, violation("secrets."+name, "not listed in the spec's secrets"))
		case value == "":
			v = append(v, violation("secrets."+name, "empty value"))
		case len(value) > maxSecretValue:
			v = append(v, violation("secrets."+name, fmt.Sprintf("value is longer than %d bytes", maxSecretValue)))
		}
	}
	return v
}

// renderViolations keeps only Render's checks that Parse didn't already report (user, revision).
func renderViolations(err error) []*errdetails.BadRequest_FieldViolation {
	var errs deployspec.Errors
	if !errors.As(err, &errs) {
		return []*errdetails.BadRequest_FieldViolation{violation("", err.Error())}
	}
	var v []*errdetails.BadRequest_FieldViolation
	for _, fe := range errs {
		switch fe.Path {
		case "revision", "environment":
			v = append(v, violation(fe.Path, fe.Message))
		}
	}
	return v
}

// violations turns deployspec errors into field violations under a prefix.
func violations(prefix string, err error) []*errdetails.BadRequest_FieldViolation {
	if err == nil {
		return nil
	}
	var errs deployspec.Errors
	if !errors.As(err, &errs) {
		return []*errdetails.BadRequest_FieldViolation{violation(prefix, err.Error())}
	}
	v := make([]*errdetails.BadRequest_FieldViolation, len(errs))
	for i, fe := range errs {
		field := prefix + fe.Path
		if fe.Path == "" {
			field = prefix[:len(prefix)-1]
		}
		v[i] = violation(field, fe.Message)
	}
	return v
}

// violation builds one field violation.
func violation(field, msg string) *errdetails.BadRequest_FieldViolation {
	return &errdetails.BadRequest_FieldViolation{Field: field, Description: msg}
}

// invalid is InvalidArgument carrying every violation as a BadRequest detail, so deploy-api can
// answer 422 with the same list.
func invalid(v []*errdetails.BadRequest_FieldViolation) error {
	st := status.New(codes.InvalidArgument, fmt.Sprintf("%d invalid field(s), first: %s: %s", len(v), v[0].GetField(), v[0].GetDescription()))
	if withDetails, err := st.WithDetails(&errdetails.BadRequest{FieldViolations: v}); err == nil {
		st = withDetails
	}
	return st.Err()
}
