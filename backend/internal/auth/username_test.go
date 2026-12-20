package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

// TestRegisterUsername checks normalization, the tenant-name rule and uniqueness at registration.
func TestRegisterUsername(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()

	u, err := s.Register(ctx, newInvite(t, s), "mo@example.com", "  MoHedine ", goodPassword)
	if err != nil || u.Username != "mohedine" {
		t.Fatalf("Register = %+v, %v; want username mohedine", u, err)
	}
	for _, bad := range []string{"", "ab", "1abc", "mo-hedine", "admin", "dev", "prod", "a12345678901234567890"} {
		if _, err := s.Register(ctx, newInvite(t, s), "x@example.com", bad, goodPassword); !errors.Is(err, ErrInvalidUsername) {
			t.Errorf("username %q: err = %v, want ErrInvalidUsername", bad, err)
		}
	}
	code := newInvite(t, s)
	if _, err := s.Register(ctx, code, "other@example.com", "mohedine", goodPassword); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("taken username: err = %v, want ErrUsernameTaken", err)
	}
	if _, err := s.Register(ctx, code, "other@example.com", "other", goodPassword); err != nil {
		t.Fatalf("the invite must stay usable after a taken username: %v", err)
	}
}

// TestSetUsername checks the CLI path for accounts created before M7.
func TestSetUsername(t *testing.T) {
	s, pool := newTestService(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO users (email, password_hash) VALUES ('old@example.com', 'h'), ('old2@example.com', 'h')`); err != nil {
		t.Fatal(err)
	}
	newUser(t, s, "new@example.com", RoleUser)

	u, err := s.SetUsername(ctx, " Old@Example.com", "Legacy")
	if err != nil || u.Username != "legacy" {
		t.Fatalf("SetUsername = %+v, %v", u, err)
	}
	cases := []struct {
		email, username string
		want            error
	}{
		{"old@example.com", "another", ErrUsernameSet},
		{"new@example.com", "another", ErrUsernameSet},
		{"nobody@example.com", "another", ErrUserNotFound},
		{"old2@example.com", "legacy", ErrUsernameTaken},
		{"old2@example.com", "qa", ErrInvalidUsername},
	}
	for _, c := range cases {
		if _, err := s.SetUsername(ctx, c.email, c.username); !errors.Is(err, c.want) {
			t.Errorf("SetUsername(%s, %s) = %v, want %v", c.email, c.username, err, c.want)
		}
	}
}

// TestRegisterUsernameHTTP checks the error keys the frontend shows.
func TestRegisterUsernameHTTP(t *testing.T) {
	h, s := newTestAPI(t)
	body := func(email, username string) string {
		b, _ := json.Marshal(registerRequest{InviteCode: newInvite(t, s), Email: email, Username: username, Password: goodPassword})
		return string(b)
	}
	rec := do(h, http.MethodPost, "/api/auth/register", body("a@example.com", "alice"), "")
	var got registerResponse
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Username != "alice" {
		t.Fatalf("register = %d %s", rec.Code, rec.Body)
	}
	for _, tc := range []struct {
		email, username, key string
		status               int
	}{
		{"b@example.com", "admin", "invalid_username", http.StatusBadRequest},
		{"c@example.com", "x", "invalid_username", http.StatusBadRequest},
		{"d@example.com", "alice", "username_taken", http.StatusConflict},
	} {
		rec := do(h, http.MethodPost, "/api/auth/register", body(tc.email, tc.username), "")
		if code, key := rec.Code, errorCode(t, rec); code != tc.status || key != tc.key {
			t.Errorf("%s: %d %s, want %d %s", tc.username, code, key, tc.status, tc.key)
		}
	}
}

// TestVerifyUsername checks X-User-Name: set with a username, absent for an account without one.
func TestVerifyUsername(t *testing.T) {
	h, s := newTestAPI(t)
	u := newUser(t, s, "named@example.com", RoleUser)
	if rec := verify(s, login(t, h, u.Email).Value, nil); rec.Header().Get(HeaderUserName) != u.Username || u.Username == "" {
		t.Fatalf("%s = %q, want %q", HeaderUserName, rec.Header().Get(HeaderUserName), u.Username)
	}
	if _, err := s.pool.Exec(context.Background(), `UPDATE users SET username = NULL WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	rec := verify(s, login(t, h, u.Email).Value, nil)
	if _, set := rec.Header()[HeaderUserName]; rec.Code != http.StatusOK || set {
		t.Fatalf("legacy account: status %d, %s set = %v", rec.Code, HeaderUserName, set)
	}
}
