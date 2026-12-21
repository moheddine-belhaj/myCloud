// Package deployer implements the gRPC DeployerService (proto/mycloud/deployer/v1). Every request
// is validated in full (InvalidArgument with field violations); Apply and Delete then write or
// remove the tenant's secret values in Vault (M7 PR 4b) and its two Argo CD Applications (PR 4a).
// WatchStatus comes in PR 5. See README.md.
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
	"github.com/moheddine-belhaj/mycloud/backend/internal/vault"
)

// maxSecretValue caps one secret value; Vault and env vars don't need more.
const maxSecretValue = 4096

// maxSecretVersions is how many versions of a tenant's Vault entry Vault keeps.
const maxSecretVersions = 5

// Kube is the part of the Kubernetes API the deployer uses; *kube.Client in a pod, a fake in tests.
type Kube interface {
	Apply(ctx context.Context, path string, obj any, fieldManager string) error
	Delete(ctx context.Context, path string) error
}

// Secrets is the part of Vault the deployer uses; *vault.Client in a pod, a fake in tests. It
// can write and delete tenant entries, never read a value back.
type Secrets interface {
	Metadata(ctx context.Context, path string) (*vault.Metadata, error)
	Write(ctx context.Context, path string, values map[string]string, exists bool) (int, error)
	SetNames(ctx context.Context, path string, names []string, maxVersions int) error
	Destroy(ctx context.Context, path string) error
}

// Server is the DeployerService. The embedded Unimplemented server answers methods added to the
// proto later until they are written here.
type Server struct {
	deployerv1.UnimplementedDeployerServiceServer
	cfg     Config
	kube    Kube
	secrets Secrets
}

// New returns the service for cfg. With a nil kube (outside a cluster) requests are still
// validated, then answered with FailedPrecondition; with nil secrets, so are apps with secrets.
func New(cfg Config, kube Kube, secrets Secrets) *Server {
	return &Server{cfg: cfg, kube: kube, secrets: secrets}
}

// Apply validates the request, stores secret values in Vault, then server-side applies the
// tenant's Applications: base first (namespace, quota, policies), then the app, which Argo CD
// retries until base has synced.
func (s *Server) Apply(ctx context.Context, req *deployerv1.ApplyRequest) (*deployerv1.ApplyResponse, error) {
	rel, err := CheckApply(req, s.cfg.Env)
	if err != nil {
		return nil, err
	}
	if s.kube == nil {
		return nil, status.Error(codes.FailedPrecondition, "no Kubernetes access: the deployer is not running in a pod")
	}
	if err := s.storeSecrets(ctx, rel, req.GetSecrets()); err != nil {
		return nil, err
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
	slog.InfoContext(ctx, "applied", "user", user, "app", name, "env", s.cfg.Env, "revision", resp.Revision,
		"namespace", resp.Namespace, "secrets", len(rel.App.Secrets), "secrets_version", rel.App.SecretsVersion)
	return resp, nil
}

// storeSecrets writes the values sent with this deploy to the tenant's Vault entry, merged with
// what is stored, and puts the entry's version into the chart values. A name the spec lists needs
// a value either now or from an earlier deploy; the stored names come from the entry's metadata,
// so no value is ever read back.
func (s *Server) storeSecrets(ctx context.Context, rel *deployspec.Release, given map[string]string) error {
	names := rel.App.Secrets
	if len(names) == 0 {
		return nil
	}
	if s.secrets == nil {
		return status.Error(codes.FailedPrecondition, "no Vault access: VAULT_ADDR is not set")
	}
	path := deployspec.SecretPath(rel.App.User, rel.App.App, s.cfg.Env)
	md, err := s.secrets.Metadata(ctx, path)
	if err != nil {
		return vaultError("read secret metadata", err)
	}
	stored := map[string]bool{}
	version := 0
	if md != nil {
		version = md.CurrentVersion
		for _, n := range md.Names {
			stored[n] = true
		}
	}
	var v []*errdetails.BadRequest_FieldViolation
	for _, n := range names {
		if _, sent := given[n]; !sent && !stored[n] {
			v = append(v, violation("secrets."+n, "no value stored yet: send it with this deploy"))
		}
	}
	if len(v) > 0 {
		return invalid(v)
	}
	if len(given) > 0 {
		if version, err = s.secrets.Write(ctx, path, given, md != nil); err != nil {
			return vaultError("write secrets", err)
		}
		for n := range given {
			stored[n] = true
		}
		all := make([]string, 0, len(stored))
		for n := range stored {
			all = append(all, n)
		}
		slices.Sort(all)
		if err := s.secrets.SetNames(ctx, path, all, maxSecretVersions); err != nil {
			return vaultError("record secret names", err)
		}
	}
	rel.App.SecretsVersion = version
	return nil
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
	if s.secrets != nil {
		if err := s.secrets.Destroy(ctx, deployspec.SecretPath(user, name, s.cfg.Env)); err != nil {
			return nil, vaultError("delete secrets", err)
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

// vaultError maps a Vault failure like kubeError: PermissionDenied when the policy refused,
// Unavailable when Vault is sealed, overloaded or unreachable.
func vaultError(what string, err error) error {
	var ve *vault.Error
	if !errors.As(err, &ve) {
		return status.Errorf(codes.Unavailable, "%s: %v", what, err)
	}
	code := codes.Internal
	switch {
	case ve.Code == http.StatusForbidden:
		code = codes.PermissionDenied
	case ve.Code == http.StatusNotFound:
		code = codes.FailedPrecondition
	case ve.Code == http.StatusTooManyRequests || ve.Code >= 500:
		code = codes.Unavailable
	}
	return status.Errorf(code, "%s: %s", what, ve.Error())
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
