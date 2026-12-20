package migrations_test

import (
	"context"
	"testing"

	"github.com/moheddine-belhaj/mycloud/backend/internal/database"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi/migrations"
	"github.com/moheddine-belhaj/mycloud/backend/internal/testdb"
)

// TestUpTwiceAndLiveNames applies the schema twice (idempotent) and checks a live name is unique.
func TestUpTwiceAndLiveNames(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	m := database.NewMigrator(pool, migrations.FS)
	if err := m.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if err := m.Up(ctx); err != nil {
		t.Fatalf("Up again: %v", err)
	}
	q := `INSERT INTO apps (owner_id, owner_name, name, deleted_at) VALUES (gen_random_uuid(), 'mo', 'demo', $1)`
	if _, err := pool.Exec(ctx, q, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, q, nil); err == nil {
		t.Fatal("two live apps with the same owner and name")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO apps (owner_id, owner_name, name, deleted_at) VALUES (gen_random_uuid(), 'mo', 'demo', now())`); err != nil {
		t.Fatalf("a deleted app must not block the name: %v", err)
	}
}
