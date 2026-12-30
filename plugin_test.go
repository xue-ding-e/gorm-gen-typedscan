package typedscan_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"

	"github.com/xue-ding-e/gorm-gen-typedscan"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/read"
)

func database(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { check(t, pool.Close()) })
	return db
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func populate(t *testing.T, db *gorm.DB) {
	t.Helper()
	check(t, db.AutoMigrate(&model.Record{}, &model.Item{}, &model.Hooked{}, &model.Complex{}))
	at := time.Date(2020, 5, 8, 13, 25, 56, 0, time.UTC)
	notes := "label"
	for i := 1; i <= 6; i++ {
		r := model.Record{ID: uint(i), TenantID: 1, Revision: -18, Name: fmt.Sprint("entry", i), Status: -5, Active: true, Price: 1.75, StartsAt: at, Details: model.Details{Label: notes, Limit: 20}}
		if i%2 == 0 {
			r.Notes = &notes
			r.EndsAt = &at
			r.Payload = []byte{byte(i), 0, 255}
			r.Code = sql.NullString{String: "tag", Valid: true}
		}
		if i == 5 {
			r.TenantID = 2
		}
		check(t, db.Create(&r).Error)
	}
	check(t, db.Delete(&model.Record{}, 6).Error)
	check(t, db.Create(&model.Item{ID: 1, RecordID: 1, Attrs: []string{"abc", "def"}}).Error)
	check(t, db.Create(&model.Hooked{ID: 1}).Error)
	check(t, db.Create(&model.Complex{ID: 1, Info: &model.Details{Label: "x"}, WriteOnly: "sample", Field: "mapped"}).Error)
}

func install(t *testing.T, db *gorm.DB) *typedscan.Stats {
	t.Helper()
	stats := new(typedscan.Stats)
	check(t, db.Use(typedscan.New(read.TypedModels()...).WithStats(stats)))
	return stats
}

func TestRowsAndCallbacks(t *testing.T) {
	db := database(t)
	populate(t, db)
	var before, after atomic.Int64
	check(t, db.Callback().Query().Before("gorm:query").Register("test:tenant", func(tx *gorm.DB) {
		before.Add(1)
		tx.Statement.AddClause(clause.Where{Exprs: []clause.Expression{clause.Eq{Column: clause.Column{Name: "tenant_id"}, Value: 1}}})
	}))
	check(t, db.Callback().Query().After("gorm:query").Register("test:after", func(*gorm.DB) { after.Add(1) }))
	var want []*model.Record
	check(t, db.Order("id").Find(&want).Error)
	if len(want) != 4 {
		t.Fatalf("baseline: %d", len(want))
	}
	stats := install(t, db)
	for i := 0; i < 2; i++ {
		var got []*model.Record
		tx := db.WithContext(context.Background()).Session(&gorm.Session{PrepareStmt: i == 1}).Order("id").Find(&got)
		check(t, tx.Error)
		if tx.RowsAffected != 4 || !reflect.DeepEqual(got, want) {
			t.Fatalf("rows: %#v", got)
		}
	}
	var values []model.Record
	values = append(values, model.Record{ID: 90, Name: "stale"})
	tx := db.Order("id").Find(&values)
	check(t, tx.Error)
	if len(values) != len(want) {
		t.Fatal(len(values))
	}
	for i := range values {
		if !reflect.DeepEqual(values[i], *want[i]) {
			t.Fatal(i, values[i])
		}
	}
	var first, last model.Record
	check(t, db.First(&first).Error)
	check(t, db.Last(&last).Error)
	if !reflect.DeepEqual(first, *want[0]) || !reflect.DeepEqual(last, *want[3]) {
		t.Fatal(first, last)
	}
	for _, id := range []int{5, 6, 45} {
		var got model.Record
		tx = db.Where("id = ?", id).Take(&got)
		if !errors.Is(tx.Error, gorm.ErrRecordNotFound) || tx.RowsAffected != 0 {
			t.Fatalf("id=%d: %v", id, tx.Error)
		}
	}
	var empty []*model.Record
	check(t, db.Where("id = ?", 45).Find(&empty).Error)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty: %#v", empty)
	}
	if stats.Typed.Load() != 9 || stats.Fallback.Load() != 0 || before.Load() != 10 || after.Load() != 10 {
		t.Fatalf("typed=%d fallback=%d before=%d after=%d", stats.Typed.Load(), stats.Fallback.Load(), before.Load(), after.Load())
	}
}

func TestProjectionsAndFallback(t *testing.T) {
	db := database(t)
	populate(t, db)
	stats := install(t, db)
	var x model.Record
	check(t, db.Select("status", "extra_label", "id").Where("id = ?", 1).Take(&x).Error)
	if x.ID != 1 || x.Name != "" || x.Status != -5 || x.Details.Label != "label" {
		t.Fatalf("%+v", x)
	}
	var complex model.Complex
	check(t, db.Select("custom_name").Take(&complex).Error)
	if complex.Field != "mapped" {
		t.Fatal(complex)
	}
	var fresh model.Record
	check(t, db.Select("NULL AS name, NULL AS revision, NULL AS active, NULL AS status, NULL AS starts_at").Take(&fresh).Error)
	if !reflect.DeepEqual(fresh, model.Record{}) {
		t.Fatal(fresh)
	}
	if stats.Typed.Load() != 3 {
		t.Fatalf("typed=%d", stats.Typed.Load())
	}

	var item model.Item
	check(t, db.First(&item).Error)
	if !reflect.DeepEqual(item.Attrs, []string{"abc", "def"}) {
		t.Fatal(item)
	}
	item = model.Item{}
	check(t, db.Preload("Record").Take(&item).Error)
	if item.Record.ID != 1 {
		t.Fatal(item)
	}
	var joined model.Item
	check(t, db.Joins("Record").Take(&joined).Error)
	if joined.Record.ID != 1 {
		t.Fatal(joined)
	}
	var hook model.Hooked
	check(t, db.First(&hook).Error)
	if hook.Calls != 1 {
		t.Fatal(hook)
	}
	complex = model.Complex{}
	check(t, db.First(&complex).Error)
	if complex.Info == nil || complex.Info.Label != "x" || complex.WriteOnly != "" {
		t.Fatal(complex)
	}
	populated := model.Record{ID: 2, Name: "preserved"}
	check(t, db.Select("id").First(&populated).Error)
	if populated.ID != 2 || populated.Name != "preserved" {
		t.Fatal(populated)
	}
	n := stats.Fallback.Load()
	for _, projection := range []string{"id, id", "id, 1 AS unexpected"} {
		var dst []*model.Record
		check(t, db.Select(projection).Find(&dst).Error)
		if len(dst) != 5 {
			t.Fatal(len(dst))
		}
	}
	if stats.Fallback.Load() != n+2 || n < 6 {
		t.Fatalf("fallbacks=%d, before=%d", stats.Fallback.Load(), n)
	}
}

func TestNoReplayAndTransaction(t *testing.T) {
	db := database(t)
	populate(t, db)
	stats := install(t, db)
	var calls atomic.Int64
	check(t, db.Callback().Query().Before("gorm:query").Register("test:before", func(*gorm.DB) { calls.Add(1) }))
	var row model.Record
	tx := db.Select("65536 AS status").Take(&row)
	if tx.Error == nil || !strings.Contains(tx.Error.Error(), "out of range") || tx.RowsAffected != 1 || calls.Load() != 1 || stats.Typed.Load() != 1 {
		t.Fatalf("err=%v rows=%d calls=%d", tx.Error, tx.RowsAffected, calls.Load())
	}
	tx = db.Where("missing_field = ?", 1).Take(&row)
	if tx.Error == nil || calls.Load() != 2 {
		t.Fatalf("SQL error: %v", tx.Error)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := db.WithContext(ctx).Take(&row).Error; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	dry := db.Session(&gorm.Session{DryRun: true}).Where("id = ?", 1).Take(&model.Record{})
	if dry.Error != nil || dry.Statement.SQL.Len() == 0 || len(dry.Statement.Vars) < 1 || stats.Typed.Load() != 1 {
		t.Fatal("dry run changed behavior")
	}

	sentinel := errors.New("rollback")
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&model.Record{ID: 29, Name: "transient"}).Error; err != nil {
			return err
		}
		var r model.Record
		if err := tx.First(&r, 29).Error; err != nil {
			return err
		}
		if r.Name != "transient" {
			return errors.New("lost transaction")
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	if err := db.Take(&model.Record{}, 29).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal(err)
	}
}

func TestExplicitProjection(t *testing.T) {
	db := database(t)
	populate(t, db)
	var want []model.Summary
	check(t, db.Model(&model.Record{}).Order("id").Find(&want).Error)
	stats := install(t, db)
	var got []model.Summary
	check(t, db.Model(&model.Record{}).Order("id").Find(&got).Error)
	if !reflect.DeepEqual(want, got) || len(got) != 5 {
		t.Fatal(got)
	}
	var first model.Summary
	check(t, db.Model(&model.Record{}).Select("status", "id", "notes").Take(&first, 2).Error)
	if !reflect.DeepEqual(first, want[1]) {
		t.Fatal(first)
	}
	var fallback struct{ ID uint }
	check(t, db.Model(&model.Record{}).Select("id").Take(&fallback, 3).Error)
	if fallback.ID != 3 || stats.Typed.Load() != 2 || stats.Fallback.Load() != 1 {
		t.Fatalf("got %d hits=%d fallback=%d", fallback.ID, stats.Typed.Load(), stats.Fallback.Load())
	}
}

func TestConcurrentSessions(t *testing.T) {
	db := database(t)
	populate(t, db)
	stats := install(t, db)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 30; j++ {
				var r model.Record
				id := uint(1 + (i+j)%4)
				q := db.WithContext(context.Background())
				if j%2 == 0 {
					q = q.Select("name", "id")
				}
				if err := q.Take(&r, id).Error; err != nil || r.ID != id || r.Name != fmt.Sprint("entry", id) {
					t.Errorf("%v: %+v", err, r)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	if stats.Typed.Load() != 480 {
		t.Fatal(stats.Typed.Load())
	}
}

func TestPluginInstallation(t *testing.T) {
	db := database(t)
	defs := read.TypedModels()
	for _, p := range []*typedscan.Plugin{typedscan.New(), typedscan.New(nil), typedscan.New(defs[0], defs[0])} {
		if err := db.Use(p); err == nil {
			t.Fatal("accepted invalid configuration")
		}
	}
	var calls int
	check(t, db.Callback().Query().Replace("gorm:query", func(*gorm.DB) { calls++ }))
	if err := db.Use(typedscan.New(defs...)); err == nil {
		t.Fatal("replaced a custom callback")
	}
	check(t, db.Find(&[]model.Record{}).Error)
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestClonedConfiguration(t *testing.T) {
	primary := database(t)
	stats := install(t, primary)
	cfg := *primary.Config
	replica, err := gorm.Open(sqlite.Open(":memory:"), &cfg)
	check(t, err)
	pool, err := replica.DB()
	check(t, err)
	t.Cleanup(func() { check(t, pool.Close()) })
	for i, db := range []*gorm.DB{primary, replica} {
		check(t, db.AutoMigrate(&model.Record{}))
		check(t, db.Create(&model.Record{ID: 1, Name: fmt.Sprint(i)}).Error)
	}
	for i, db := range []*gorm.DB{primary, replica, primary} {
		var got model.Record
		check(t, db.First(&got).Error)
		if got.Name != fmt.Sprint(i%2) {
			t.Fatalf("wrong pool: %v", got)
		}
	}
	if stats.Typed.Load() != 3 {
		t.Fatal(stats.Typed.Load())
	}
	if err := primary.Use(typedscan.New(read.TypedModels()...)); !errors.Is(err, gorm.ErrRegistered) {
		t.Fatal(err)
	}
}

func TestNamingStrategy(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "ns_", NoLowerCase: true}})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	t.Cleanup(func() { check(t, pool.Close()) })
	check(t, db.AutoMigrate(&model.Record{}))
	check(t, db.Create(&model.Record{Name: "ok"}).Error)
	stats := install(t, db)
	var row model.Record
	check(t, db.First(&row).Error)
	if row.Name != "ok" || stats.Typed.Load() != 1 {
		t.Fatalf("row=%v hits=%d", row, stats.Typed.Load())
	}
}
