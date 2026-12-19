// Package deployer implements the gRPC DeployerService (proto/mycloud/deployer/v1). M7 PR 2 is
// the skeleton: every request is validated in full and answered with InvalidArgument and field
// violations, or Unimplemented until PR 4 (Apply, Delete) and PR 5 (WatchStatus). See README.md.
package deployer

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
)

// maxSecretValue caps one secret value; Vault and env vars don't need more.
const maxSecretValue = 4096

// Server is the DeployerService. The embedded Unimplemented server answers methods added to the
// proto later until they are written here.
type Server struct {
	deployerv1.UnimplementedDeployerServiceServer
}

// New returns the service.
func New() *Server {
	return &Server{}
}

// Apply validates the request; creating the Applications comes in PR 4.
func (s *Server) Apply(_ context.Context, req *deployerv1.ApplyRequest) (*deployerv1.ApplyResponse, error) {
	if _, err := CheckApply(req); err != nil {
		return nil, err
	}
	return nil, status.Error(codes.Unimplemented, "Apply: validated, deploying arrives in M7 PR 4")
}

// Delete validates the app reference; deleting comes in PR 4.
func (s *Server) Delete(_ context.Context, req *deployerv1.DeleteRequest) (*deployerv1.DeleteResponse, error) {
	if err := checkRef(req.GetApp()); err != nil {
		return nil, err
	}
	return nil, status.Error(codes.Unimplemented, "Delete: validated, deleting arrives in M7 PR 4")
}

// WatchStatus validates the app reference; streaming comes in PR 5.
func (s *Server) WatchStatus(req *deployerv1.WatchStatusRequest, _ deployerv1.DeployerService_WatchStatusServer) error {
	if err := checkRef(req.GetApp()); err != nil {
		return err
	}
	return status.Error(codes.Unimplemented, "WatchStatus: validated, streaming arrives in M7 PR 5")
}

// CheckApply validates a whole Apply request and returns the chart values it becomes. The deployer
// never trusts deploy-api: the spec is parsed and rendered again here.
func CheckApply(req *deployerv1.ApplyRequest) (*deployspec.Release, error) {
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
		rel, err = deployspec.Render(spec, user, req.GetRevision())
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
		case "revision":
			v = append(v, violation("revision", fe.Message))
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
