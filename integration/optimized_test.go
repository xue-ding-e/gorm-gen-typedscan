//go:build postgres && optimized

package integration

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gen"

	"github.com/xue-ding-e/gorm-gen-typedscan/integration/query"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
)

func preparedRoot(source query.IRecordDo) gen.ReadQuery[model.Record] {
	return gen.NewReadQuery[model.Record](source, nil)
}

// A missed update can assign a key to GORM's model even when the database
// matched no rows. Check subsequent writes and reads through the same root.
func TestPostgresUpdateIsolation(t *testing.T) {
	f := setupRows(t, false, 3)
	q := query.Use(f.fast)
	ctx := context.Background()
	read := func(root *query.Query, first, second string) {
		t.Helper()
		r := root.Record
		page := preparedRoot(r.WithContext(ctx).Select(r.ID, r.Name).Order(r.ID.Asc()))
		rows, err := page.WithContext(ctx).Where(r.ID.Gt(0)).Find()
		must(t, err)
		if len(rows) != 2 || rows[0].ID != 1 || rows[1].ID != 2 ||
			rows[0].Name != first || rows[1].Name != second {
			t.Fatal("unexpected result after sequential updates")
		}
	}
	rollback := errors.New("rollback test writes")
	err := q.Transaction(func(tx *query.Query) error {
		r := tx.Record
		key, name := r.ID.ColumnName().String(), r.Name.ColumnName().String()
		for _, step := range []struct {
			id   uint
			text string
			want int64
		}{{3, "deleted", 0}, {1, "first", 1}, {2, "second", 1}} {
			info, err := r.WithContext(ctx).Where(r.ID.Eq(step.id)).
				Updates(map[string]any{key: step.id, name: step.text})
			must(t, err)
			if info.RowsAffected != step.want {
				t.Fatalf("update %d affected %d rows, want %d", step.id, info.RowsAffected, step.want)
			}
		}
		read(tx, "first", "second")
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("unexpected transaction result: %v", err)
	}
	read(q, "record 1", "record 2")
	if f.stats.Typed.Load() != 2 || f.stats.Fallback.Load() != 0 {
		t.Fatalf("unexpected scan counts: %d/%d", f.stats.Typed.Load(), f.stats.Fallback.Load())
	}
}
