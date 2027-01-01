//go:build postgres

package integration

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm/clause"

	"github.com/xue-ding-e/gorm-gen-typedscan/integration/query"
)

// Use the same model and primary key in two physical tables. A cached table
// name or a read escaping its transaction returns the wrong value.
func TestPostgresReadIsolation(t *testing.T) {
	f := setupRows(t, false, 3)
	ctx := context.Background()
	q := query.Use(f.fast)
	base := q.Record
	name := base.TableName()
	alt := name + "_alternate"
	quote := f.native.Statement.Quote
	must(t, f.native.Exec("CREATE TEMPORARY TABLE "+quote(clause.Table{Name: alt})+
		" AS SELECT * FROM "+quote(clause.Table{Name: name})).Error)
	other := base.Table(alt)
	_, err := other.WithContext(ctx).Where(other.ID.Eq(1)).Update(other.Name, "alternate")
	must(t, err)

	check := func(root *query.Query, table, want string) {
		t.Helper()
		r := root.Record
		if r.TableName() != name {
			t.Fatalf("default table changed: %q", r.TableName())
		}
		if table != "" {
			r = *r.Table(table)
		}
		plan := preparedRoot(r.WithContext(ctx).Select(r.ID, r.Name))
		got, err := plan.WithContext(ctx).Where(r.ID.Eq(1)).Take()
		must(t, err)
		if got == nil || got.ID != 1 || got.Name != want {
			t.Fatalf("want %q, got %+v", want, got)
		}
	}

	check(q, alt, "alternate")
	check(q, "", "record 1")
	// Recreate the root here only to test isolation after a table override.
	check(query.Use(f.fast), "", "record 1")
	rollback := errors.New("rollback test write")
	err = q.Transaction(func(tx *query.Query) error {
		r := tx.Record.Table(alt)
		if _, err := r.WithContext(ctx).Where(r.ID.Eq(1)).Update(r.Name, "uncommitted"); err != nil {
			return err
		}
		check(tx, alt, "uncommitted")
		check(tx, "", "record 1")
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal("unexpected transaction result", err)
	}
	check(q, alt, "alternate")
	check(q, "", "record 1")
	if f.stats.Typed.Load() != 7 || f.stats.Fallback.Load() != 0 {
		t.Fatalf("unexpected scan counts: %d/%d", f.stats.Typed.Load(), f.stats.Fallback.Load())
	}
}
