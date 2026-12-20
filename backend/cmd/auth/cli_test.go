package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/moheddine-belhaj/mycloud/backend/internal/auth"
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth/migrations"
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth/password"
	"github.com/moheddine-belhaj/mycloud/backend/internal/database"
	"github.com/moheddine-belhaj/mycloud/backend/internal/testdb"
)

// TestSetUsernameCommand runs set-username against a real database: usage errors, success, no second change.
func TestSetUsernameCommand(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	if err := database.NewMigrator(pool, migrations.FS).Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (email, password_hash) VALUES ('old@example.com', 'h')`); err != nil {
		t.Fatal(err)
	}
	svc := auth.NewService(pool, password.NewHasher(password.DefaultParams, 1))
	var out, errOut bytes.Buffer

	if err := setUsername(ctx, svc, []string{"--email", "old@example.com"}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("missing --username: %v", err)
	}
	if err := setUsername(ctx, svc, []string{"--email", "old@example.com", "--username", "legacy"}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "is now legacy") {
		t.Fatalf("output: %q", out.String())
	}
	if err := setUsername(ctx, svc, []string{"--email", "old@example.com", "--username", "other"}, &out, &errOut); err == nil {
		t.Fatal("changed a username that was already set")
	}
}
