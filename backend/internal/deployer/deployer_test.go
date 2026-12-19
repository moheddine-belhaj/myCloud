package deployer

import (
	"context"
	"os"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
)

// demoSpec reads the demo spec shared with internal/deployspec.
func demoSpec(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../deployspec/testdata/valid/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// fields returns the field names of an InvalidArgument error's BadRequest detail.
func fields(t *testing.T, err error) map[string]bool {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != codes.InvalidArgument {
		t.Fatalf("want InvalidArgument, got %v", err)
	}
	out := map[string]bool{}
	for _, d := range st.Details() {
		if br, ok := d.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				out[fv.GetField()] = true
			}
		}
	}
	if len(out) == 0 {
		t.Fatalf("no field violations in %v", err)
	}
	return out
}

// TestApplyValidIsUnimplemented checks a valid request passes validation and then says "not yet".
func TestApplyValidIsUnimplemented(t *testing.T) {
	req := &deployerv1.ApplyRequest{
		App:      &deployerv1.AppRef{User: "mohedine", App: "demo"},
		SpecJson: demoSpec(t),
		Revision: "2",
	}
	if _, err := New().Apply(context.Background(), req); status.Code(err) != codes.Unimplemented {
		t.Fatalf("want Unimplemented, got %v", err)
	}
	rel, err := CheckApply(req)
	if err != nil || rel.App.Revision != "2" || !rel.App.Database.Wire {
		t.Fatalf("release %+v, err %v", rel, err)
	}
}

// TestApplyRefusals checks each kind of bad request lands on the right field.
func TestApplyRefusals(t *testing.T) {
	cases := map[string]struct {
		req   *deployerv1.ApplyRequest
		field string
	}{
		"no app ref":      {&deployerv1.ApplyRequest{SpecJson: demoSpec(t), Revision: "1"}, "app.user"},
		"reserved user":   {&deployerv1.ApplyRequest{App: &deployerv1.AppRef{User: "prod", App: "demo"}, SpecJson: demoSpec(t), Revision: "1"}, "app.user"},
		"name mismatch":   {&deployerv1.ApplyRequest{App: &deployerv1.AppRef{User: "mohedine", App: "other"}, SpecJson: demoSpec(t), Revision: "1"}, "spec_json.name"},
		"bad spec":        {&deployerv1.ApplyRequest{App: &deployerv1.AppRef{User: "mohedine", App: "demo"}, SpecJson: []byte(`{"version":1,"name":"demo","services":[{"id":"web","type":"node","repo":"https://github.com/a/b","port":22}]}`), Revision: "1"}, "spec_json.services[0].port"},
		"not JSON":        {&deployerv1.ApplyRequest{App: &deployerv1.AppRef{User: "mohedine", App: "demo"}, SpecJson: []byte("nope"), Revision: "1"}, "spec_json"},
		"bad revision":    {&deployerv1.ApplyRequest{App: &deployerv1.AppRef{User: "mohedine", App: "demo"}, SpecJson: demoSpec(t), Revision: "a b"}, "revision"},
		"unlisted secret": {&deployerv1.ApplyRequest{App: &deployerv1.AppRef{User: "mohedine", App: "demo"}, SpecJson: demoSpec(t), Revision: "1", Secrets: map[string]string{"STRIPE_KEY": "x"}}, "secrets.STRIPE_KEY"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := New().Apply(context.Background(), c.req)
			if got := fields(t, err); !got[c.field] {
				t.Fatalf("no violation on %q: %v", c.field, got)
			}
		})
	}
}

// TestSecretValuesNeverInErrors checks a refused secret's value doesn't show up in the error.
func TestSecretValuesNeverInErrors(t *testing.T) {
	spec := []byte(`{"version":1,"name":"shop","services":[{"id":"api","type":"node","repo":"https://github.com/a/b","secrets":["STRIPE_KEY"]}]}`)
	value := "sk_live_do_not_print_me"
	big := make([]byte, maxSecretValue+1)
	for i := range big {
		big[i] = 'x'
	}
	_, err := New().Apply(context.Background(), &deployerv1.ApplyRequest{
		App: &deployerv1.AppRef{User: "mohedine", App: "shop"}, SpecJson: spec, Revision: "1",
		Secrets: map[string]string{"OTHER": value, "STRIPE_KEY": string(big)},
	})
	got := fields(t, err)
	if !got["secrets.OTHER"] || !got["secrets.STRIPE_KEY"] {
		t.Fatalf("violations: %v", got)
	}
	for _, d := range status.Convert(err).Details() {
		if br, ok := d.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				if fv.GetDescription() == value || len(fv.GetDescription()) > 200 {
					t.Fatal("a secret value leaked into the error")
				}
			}
		}
	}
}

// TestDeleteAndWatchValidateRef checks the two spec-less methods.
func TestDeleteAndWatchValidateRef(t *testing.T) {
	s := New()
	if _, err := s.Delete(context.Background(), &deployerv1.DeleteRequest{App: &deployerv1.AppRef{User: "mohedine", App: "grafana"}}); !fields(t, err)["app.app"] {
		t.Fatal("reserved app accepted")
	}
	if _, err := s.Delete(context.Background(), &deployerv1.DeleteRequest{App: &deployerv1.AppRef{User: "mohedine", App: "demo"}}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("want Unimplemented, got %v", err)
	}
	if err := s.WatchStatus(&deployerv1.WatchStatusRequest{App: &deployerv1.AppRef{User: "Mo", App: "demo"}}, nil); !fields(t, err)["app.user"] {
		t.Fatal("bad user accepted")
	}
	if err := s.WatchStatus(&deployerv1.WatchStatusRequest{App: &deployerv1.AppRef{User: "mohedine", App: "demo"}}, nil); status.Code(err) != codes.Unimplemented {
		t.Fatalf("want Unimplemented, got %v", err)
	}
}
