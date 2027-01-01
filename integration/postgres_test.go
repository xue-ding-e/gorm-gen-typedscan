//go:build postgres

package integration

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/plugin/dbresolver"

	"github.com/xue-ding-e/gorm-gen-typedscan"
	"github.com/xue-ding-e/gorm-gen-typedscan/integration/query"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
)

type result struct {
	one  *model.Record
	many []*model.Record
}
type lookup func(uint) (result, error)
type variant struct {
	name string
	call lookup
}
type workload struct {
	name     string
	variants []variant
}

type event struct {
	SQL   string
	Args  []any
	Count int64
}

type fixture struct {
	native, fast *gorm.DB
	stats        typedscan.Stats
	events       []event
}

func must(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}

// Two complete pages, a partial page and a soft-deleted row suffice for
// functional checks. Benchmarks keep a larger range of changing inputs.
const (
	testRows  = 67
	benchRows = 2048
)

// Pin a connection so the session-local table cannot escape the fixture.
func setupRows(tb testing.TB, record bool, count int) *fixture {
	tb.Helper()
	dsn := os.Getenv("TYPEDSCAN_POSTGRES_DSN")
	if dsn == "" {
		tb.Skip("set TYPEDSCAN_POSTGRES_DSN to run PostgreSQL integration tests")
	}
	pool, err := sql.Open("pgx", dsn)
	must(tb, err)
	tb.Cleanup(func() { must(tb, pool.Close()) })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pool.Conn(ctx)
	must(tb, err)
	tb.Cleanup(func() { must(tb, conn.Close()) })
	f := new(fixture)
	open := func() *gorm.DB {
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{Logger: logger.Discard})
		must(tb, err)
		if record {
			must(tb, db.Callback().Query().After("gorm:query").Register("test:record", func(tx *gorm.DB) {
				s := tx.Statement
				f.events = append(f.events, event{s.SQL.String(), append([]any(nil), s.Vars...), tx.RowsAffected})
			}))
		}
		return db
	}
	f.native = open()
	f.fast = open()
	must(tb, f.fast.Use(typedscan.New(query.TypedModels()...).WithStats(&f.stats)))

	stmt := gorm.Statement{DB: f.native}
	must(tb, stmt.Parse(&model.Record{}))
	var columns []string
	for _, name := range stmt.Schema.DBNames {
		field := stmt.Schema.FieldsByDBName[name]
		definition := stmt.Quote(name) + " " + f.native.Migrator().FullDataTypeOf(field).SQL
		if field.PrimaryKey {
			definition += " PRIMARY KEY"
		}
		columns = append(columns, definition)
	}
	table := stmt.Quote(stmt.Table)
	must(tb, f.native.Exec("CREATE TEMPORARY TABLE "+table+" ("+strings.Join(columns, ",")+")").Error)
	now := time.Date(2024, 7, 1, 1, 2, 3, 0, time.UTC)
	rows := make([]model.Record, count)
	for i := range rows {
		v := fmt.Sprintf("record %d", i+1)
		r := model.Record{ID: uint(i + 1), TenantID: i % 8, Name: v, Revision: int64(-i), Status: -3, Price: 2.125, StartsAt: now, Details: model.Details{Label: v, Limit: 42}}
		if i%3 == 0 {
			r.Notes = &v
			r.EndsAt = &now
			r.Active = true
			r.Payload = []byte{1, 2, 3}
			r.Code = sql.NullString{String: v, Valid: true}
		}
		rows[i] = r
	}
	must(tb, f.native.CreateInBatches(&rows, 128).Error)
	must(tb, f.native.Delete(&model.Record{}, count).Error)
	must(tb, f.native.Exec("ANALYZE "+table).Error)
	return f
}

func generated(db *gorm.DB, many bool) lookup {
	r := query.Use(db).Record
	ctx := context.Background()
	if many {
		return func(id uint) (result, error) {
			rows, err := r.WithContext(ctx).Where(r.ID.Gt(id)).Order(r.ID.Asc()).Limit(32).Find()
			return result{many: rows}, err
		}
	}
	return func(id uint) (result, error) {
		row, err := r.WithContext(ctx).Where(r.ID.Eq(id)).Take()
		return result{one: row}, err
	}
}

func native(db *gorm.DB, many bool) lookup {
	r := query.Use(db).Record
	idCol := clause.Column{Table: r.TableName(), Name: r.ID.ColumnName().String()}
	order := db.Statement.Quote(idCol) + " ASC"
	ctx := context.Background()
	if many {
		return func(id uint) (result, error) {
			var rows []*model.Record
			tx := db.WithContext(ctx).Where(clause.Gt{Column: idCol, Value: id}).Order(order).Limit(32).Find(&rows)
			return result{many: rows}, tx.Error
		}
	}
	return func(id uint) (result, error) {
		row := new(model.Record)
		tx := db.WithContext(ctx).Where(clause.Eq{Column: idCol, Value: id}).Take(row)
		if tx.Error != nil {
			return result{}, tx.Error
		}
		return result{one: row}, nil
	}
}

func (f *fixture) workloads() []workload {
	var all []workload
	for _, name := range []string{"take", "page32"} {
		many := name == "page32"
		all = append(all, workload{name, []variant{
			{"GORM", native(f.native, many)},
			{"Gen", generated(f.native, many)},
			{"GenTyped", generated(f.fast, many)},
			{"GORMTyped", native(f.fast, many)},
		}})
	}
	return all
}

// The last row is soft-deleted. Check the reference independently so an
// error shared by all four implementations cannot silently pass the test.
func checkReference(t *testing.T, name string, id uint, got result, err error) {
	t.Helper()
	if name == "take" {
		if id >= testRows {
			if !errors.Is(err, gorm.ErrRecordNotFound) || got.one != nil {
				t.Fatalf("id=%d expected no row, got %+v, %v", id, got.one, err)
			}
			return
		}
		must(t, err)
		if got.one == nil || got.one.ID != id || got.one.Name != fmt.Sprintf("record %d", id) {
			t.Fatalf("id=%d unexpected row %+v", id, got.one)
		}
		return
	}
	must(t, err)
	want := min(32, max(0, testRows-1-int(id)))
	if len(got.many) != want {
		t.Fatalf("after %d: got %d rows, want %d", id, len(got.many), want)
	}
	for i, row := range got.many {
		if row == nil || row.ID != id+uint(i)+1 {
			t.Fatalf("after %d: unexpected row %d: %+v", id, i, row)
		}
	}
}

func TestPostgresEquivalent(t *testing.T) {
	f := setupRows(t, true, testRows)
	checkEquivalent(t, f, f.workloads())
}

func checkEquivalent(t *testing.T, f *fixture, workloads []workload) {
	t.Helper()
	// Compare the reference across separate builds without logging row data.
	digest := sha256.New()
	enc := json.NewEncoder(digest)
	for _, w := range workloads {
		t.Run(w.name, func(t *testing.T) {
			for _, id := range []uint{1, 2, 3, testRows - 33, testRows - 32, testRows - 1, testRows, testRows + 1} {
				f.events = nil
				var want result
				var wantErr error
				for i, v := range w.variants {
					before := f.stats.Typed.Load()
					got, err := v.call(id)
					if (f.stats.Typed.Load()-before == 1) != strings.HasSuffix(v.name, "Typed") {
						t.Fatalf("%s id=%d unexpected scanner path", v.name, id)
					}
					if i == 0 {
						want, wantErr = got, err
						checkReference(t, w.name, id, got, err)
					}
					if !errors.Is(err, wantErr) || !reflect.DeepEqual(got, want) {
						t.Fatalf("%s id=%d result mismatch: %v", v.name, id, err)
					}
					if len(f.events) != i+1 || !reflect.DeepEqual(f.events[0], f.events[i]) {
						t.Fatalf("SQL, parameters or row count changed: %#v", f.events)
					}
				}
				for _, arg := range f.events[0].Args {
					must(t, enc.Encode(fmt.Sprintf("%T", arg)))
				}
				must(t, enc.Encode([]any{w.name, id, f.events[0], want.one, want.many, fmt.Sprint(wantErr)}))
			}
		})
	}
	t.Logf("reference %s %x", t.Name(), digest.Sum(nil))
	if n := f.stats.Typed.Load(); n != 32 || f.stats.Fallback.Load() != 0 {
		t.Fatalf("unexpected scan counts: %d/%d", n, f.stats.Fallback.Load())
	}
}

func TestPostgresWithResult(t *testing.T) {
	f := setupRows(t, false, 6)
	info := gorm.WithResult()
	got, err := gorm.G[model.Record](f.fast, info).Limit(5).Find(context.Background())
	must(t, err)
	if len(got) != 5 || info.RowsAffected != 5 || f.stats.Fallback.Load() != 1 {
		t.Fatalf("rows=%d affected=%d fallback=%d", len(got), info.RowsAffected, f.stats.Fallback.Load())
	}
}

func TestPostgresRouting(t *testing.T) {
	main, replica := setupRows(t, false, 2), setupRows(t, false, 2)
	must(t, replica.native.Model(&model.Record{}).Where("id = ?", 1).Update("name", "replica").Error)
	must(t, main.fast.Use(dbresolver.Register(dbresolver.Config{
		Replicas: []gorm.Dialector{postgres.New(postgres.Config{Conn: replica.native.ConnPool})},
	})))
	for _, tc := range []struct {
		db   *gorm.DB
		want string
	}{
		{main.fast, "replica"},
		{main.fast.Clauses(dbresolver.Write), "record 1"},
		{main.fast.Clauses(dbresolver.Read), "replica"},
	} {
		var row model.Record
		must(t, tc.db.First(&row, 1).Error)
		if row.Name != tc.want {
			t.Fatalf("got %q, want %q", row.Name, tc.want)
		}
	}
	if main.stats.Typed.Load() != 3 {
		t.Fatalf("hits=%d", main.stats.Typed.Load())
	}
}

func BenchmarkPostgres(b *testing.B) {
	f := setupRows(b, false, benchRows)
	benchmarkWorkloads(b, f, f.workloads())
}

func benchmarkWorkloads(b *testing.B, f *fixture, workloads []workload) {
	b.Helper()
	for _, w := range workloads {
		for _, v := range w.variants {
			b.Run(w.name+"/"+v.name, func(b *testing.B) {
				_, err := v.call(1)
				must(b, err)
				before := f.stats.Typed.Load()
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					id := uint(1 + (i*631)%2000)
					r, err := v.call(id)
					if err != nil || (w.name == "take" && (r.one == nil || r.one.ID != id)) || (w.name == "page32" && (len(r.many) != 32 || r.many[0].ID != id+1)) {
						b.Fatalf("id=%d: %v", id, err)
					}
				}
				b.StopTimer()
				var want uint64
				if strings.HasSuffix(v.name, "Typed") {
					want = uint64(b.N)
				}
				if f.stats.Typed.Load()-before != want || f.stats.Fallback.Load() != 0 {
					b.Fatal("unexpected scan counts")
				}
			})
		}
	}
}
