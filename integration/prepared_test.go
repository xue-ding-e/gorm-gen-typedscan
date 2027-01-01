//go:build postgres

package integration

import (
	"context"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/xue-ding-e/gorm-gen-typedscan/integration/query"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
)

// Both APIs prepare the projection and ordering once. Each lookup binds a
// fresh context and predicate. Neither path caches a result or a parameter.
func preparedGen(db *gorm.DB, many bool) lookup {
	r := query.Use(db).Record
	ctx := context.Background()
	source := r.WithContext(ctx).Select(r.ID, r.Name, r.Status, r.Notes, r.Code, r.Revision)
	if many {
		source = source.Order(r.ID.Asc()).Limit(32)
	}
	root := preparedRoot(source)
	if many {
		return func(id uint) (result, error) {
			rows, err := root.WithContext(ctx).Where(r.ID.Gt(id)).Find()
			return result{many: rows}, err
		}
	}
	return func(id uint) (result, error) {
		row, err := root.WithContext(ctx).Where(r.ID.Eq(id)).Take()
		return result{one: row}, err
	}
}

func preparedNative(db *gorm.DB, many bool) lookup {
	r := query.Use(db).Record
	ctx := context.Background()
	column := func(name string) clause.Column {
		return clause.Column{Table: r.TableName(), Name: name}
	}
	idCol := column(r.ID.ColumnName().String())
	quote := db.Statement.Quote
	root := db.Model(&model.Record{}).Select([]string{
		quote(idCol), quote(column(r.Name.ColumnName().String())),
		quote(column(r.Status.ColumnName().String())), quote(column(r.Notes.ColumnName().String())),
		quote(column(r.Code.ColumnName().String())), quote(column(r.Revision.ColumnName().String())),
	})
	if many {
		root = root.Order(quote(idCol) + " ASC").Limit(32)
	}
	root = root.Session(&gorm.Session{})
	if many {
		return func(id uint) (result, error) {
			var rows []*model.Record
			tx := root.WithContext(ctx).Where(clause.Gt{Column: idCol, Value: id}).Find(&rows)
			return result{many: rows}, tx.Error
		}
	}
	return func(id uint) (result, error) {
		row := new(model.Record)
		tx := root.WithContext(ctx).Where(clause.Eq{Column: idCol, Value: id}).Take(row)
		if tx.Error != nil {
			return result{}, tx.Error
		}
		return result{one: row}, nil
	}
}

func (f *fixture) prepared() []workload {
	var all []workload
	for _, name := range []string{"take", "page32"} {
		many := name == "page32"
		all = append(all, workload{name, []variant{
			{"GORM", preparedNative(f.native, many)},
			{"Gen", preparedGen(f.native, many)},
			{"GenTyped", preparedGen(f.fast, many)},
			{"GORMTyped", preparedNative(f.fast, many)},
		}})
	}
	return all
}

func TestPostgresPrepared(t *testing.T) {
	f := setupRows(t, true, testRows)
	checkEquivalent(t, f, f.prepared())
}

func BenchmarkPostgresPrepared(b *testing.B) {
	f := setupRows(b, false, benchRows)
	benchmarkWorkloads(b, f, f.prepared())
}
