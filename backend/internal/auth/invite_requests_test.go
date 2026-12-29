package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// requestBody is a valid invite request; change fills in other values.
func requestBody(change func(*InviteRequestInput)) string {
	in := InviteRequestInput{
		FullName: "Ada Lovelace", Email: "ada@example.com", Username: "ada", Project: "engine",
		Description: "A small API that stores notes in a database.", Stack: "node-pg",
		Repo: "https://github.com/ada/engine",
	}
	if change != nil {
		change(&in)
	}
	b, _ := json.Marshal(in)
	return string(b)
}

func TestNormalizeInviteRequest(t *testing.T) {
	tests := []struct {
		name   string
		change func(*InviteRequestInput)
		want   error
	}{
		{"valid", nil, nil},
		{"no repo", func(in *InviteRequestInput) { in.Repo = "" }, nil},
		{"short name", func(in *InviteRequestInput) { in.FullName = " A " }, ErrInvalidFullName},
		{"long name", func(in *InviteRequestInput) { in.FullName = strings.Repeat("a", 101) }, ErrInvalidFullName},
		{"bad email", func(in *InviteRequestInput) { in.Email = "ada@" }, ErrInvalidEmail},
		{"bad username", func(in *InviteRequestInput) { in.Username = "1ada" }, ErrInvalidUsername},
		{"reserved username", func(in *InviteRequestInput) { in.Username = "admin" }, ErrInvalidUsername},
		{"bad project", func(in *InviteRequestInput) { in.Project = "my app" }, ErrInvalidProject},
		{"reserved project", func(in *InviteRequestInput) { in.Project = "api" }, ErrInvalidProject},
		{"short description", func(in *InviteRequestInput) { in.Description = "short" }, ErrInvalidDescription},
		{"unknown stack", func(in *InviteRequestInput) { in.Stack = "php" }, ErrInvalidStack},
		{"not github", func(in *InviteRequestInput) { in.Repo = "https://gitlab.com/ada/engine" }, ErrInvalidRepo},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var in InviteRequestInput
			_ = json.Unmarshal([]byte(requestBody(tc.change)), &in)
			got, err := normalizeInviteRequest(in)
			if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if err == nil && (got.Email != strings.ToLower(got.Email) || got.FullName != strings.TrimSpace(got.FullName)) {
				t.Errorf("not normalized: %+v", got)
			}
		})
	}
}

func TestInviteRequestFlowHTTP(t *testing.T) {
	rec := newFakeRecorder()
	h, s := newRecordedAPI(t, nil, rec)
	admin := newUser(t, s, "admin@example.com", RoleAdmin)
	newUser(t, s, "user@example.com", RoleUser)
	enableTOTPFor(t, s, admin)
	adminCookie := login(t, h, "admin@example.com").Value
	userCookie := login(t, h, "user@example.com").Value

	if r := do(h, http.MethodPost, "/api/auth/invite-requests", requestBody(nil), ""); r.Code != http.StatusCreated {
		t.Fatalf("request = %d %s, want 201", r.Code, r.Body)
	}
	if rec.requests != 1 {
		t.Errorf("recorded requests = %d, want 1", rec.requests)
	}
	if r := do(h, http.MethodPost, "/api/auth/invite-requests", requestBody(func(in *InviteRequestInput) { in.Username = "ada2" }), ""); r.Code != http.StatusConflict || errorCode(t, r) != "request_pending" {
		t.Errorf("second open request for the email = %d %s, want 409 request_pending", r.Code, r.Body)
	}
	taken := requestBody(func(in *InviteRequestInput) { in.Email = "bob@example.com"; in.Username = testName("user@example.com") })
	if r := do(h, http.MethodPost, "/api/auth/invite-requests", taken, ""); r.Code != http.StatusConflict || errorCode(t, r) != "username_taken" {
		t.Errorf("username of an account = %d %s, want 409 username_taken", r.Code, r.Body)
	}
	if r := do(h, http.MethodPost, "/api/auth/invite-requests", requestBody(func(in *InviteRequestInput) { in.Stack = "php" }), ""); r.Code != http.StatusBadRequest || errorCode(t, r) != "invalid_stack" {
		t.Errorf("bad stack = %d %s, want 400 invalid_stack", r.Code, r.Body)
	}

	if r := do(h, http.MethodGet, "/api/auth/invite-requests", "", userCookie); r.Code != http.StatusForbidden {
		t.Errorf("list as user = %d, want 403", r.Code)
	}
	r := do(h, http.MethodGet, "/api/auth/invite-requests", "", adminCookie)
	var list []InviteRequest
	if err := json.NewDecoder(r.Body).Decode(&list); err != nil || r.Code != http.StatusOK || len(list) != 1 {
		t.Fatalf("list = %d %v %+v, want one request", r.Code, err, list)
	}
	if got := list[0]; got.Email != "ada@example.com" || got.Project != "engine" || got.Repo == "" {
		t.Errorf("listed request = %+v", got)
	}

	path := "/api/auth/invite-requests/" + list[0].ID.String()
	if r := do(h, http.MethodPost, path+"/accept", `{}`, userCookie); r.Code != http.StatusForbidden {
		t.Errorf("accept as user = %d, want 403", r.Code)
	}
	r = do(h, http.MethodPost, path+"/accept", `{"expiresInHours":48}`, adminCookie)
	var acc AcceptedRequest
	if err := json.NewDecoder(r.Body).Decode(&acc); err != nil || r.Code != http.StatusOK || len(acc.Code) != 43 || acc.Email != "ada@example.com" {
		t.Fatalf("accept = %d %v %+v", r.Code, err, acc)
	}
	if r := do(h, http.MethodPost, path+"/accept", `{}`, adminCookie); r.Code != http.StatusNotFound {
		t.Errorf("accept twice = %d, want 404", r.Code)
	}
	if r := do(h, http.MethodPost, "/api/auth/invite-requests/not-a-uuid/decline", "", adminCookie); r.Code != http.StatusNotFound {
		t.Errorf("decline bad id = %d, want 404", r.Code)
	}

	body, _ := json.Marshal(registerRequest{InviteCode: acc.Code, Email: "ada@example.com", Username: "ada", Password: goodPassword})
	if r := do(h, http.MethodPost, "/api/auth/register", string(body), ""); r.Code != http.StatusCreated {
		t.Fatalf("register with the accepted code = %d %s", r.Code, r.Body)
	}
	if n, err := s.DeleteOldInviteRequests(context.Background()); err != nil || n != 1 {
		t.Errorf("cleanup after the invite was used = %d %v, want 1", n, err)
	}
}

func TestDeclineAndRetention(t *testing.T) {
	h, s := newTestAPI(t)
	admin := newUser(t, s, "admin@example.com", RoleAdmin)
	enableTOTPFor(t, s, admin)
	adminCookie := login(t, h, "admin@example.com").Value
	ctx := context.Background()

	id, err := s.RequestInvite(ctx, InviteRequestInput{
		FullName: "Grace Hopper", Email: "grace@example.com", Username: "grace", Project: "cobol",
		Description: "A compiler playground for my students.", Stack: "other",
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := do(h, http.MethodPost, "/api/auth/invite-requests/"+id.String()+"/decline", "", adminCookie); r.Code != http.StatusNoContent {
		t.Fatalf("decline = %d %s, want 204", r.Code, r.Body)
	}
	if _, err := s.RequestInvite(ctx, InviteRequestInput{
		FullName: "Grace Hopper", Email: "grace@example.com", Username: "grace", Project: "cobol",
		Description: "Asking again after the first answer.", Stack: "other",
	}); err != nil {
		t.Errorf("a new request after a decline: %v", err)
	}
	if n, _ := s.DeleteOldInviteRequests(ctx); n != 0 {
		t.Errorf("deleted %d fresh requests, want 0", n)
	}
	if _, err := s.pool.Exec(ctx, "UPDATE invite_requests SET created_at = now() - interval '181 days', decided_at = CASE WHEN status = 'pending' THEN NULL ELSE now() - interval '181 days' END"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.DeleteOldInviteRequests(ctx); err != nil || n != 2 {
		t.Errorf("deleted %d %v, want both requests after 180 days", n, err)
	}
}
