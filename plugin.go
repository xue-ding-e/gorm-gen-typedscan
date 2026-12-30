// Package typedscan maps SQL rows directly into generated model destinations.
// Install a plugin once on a base DB, before sharing it with other goroutines.
package typedscan

//go:generate go run ./internal/fixture/cmd

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/schema"
)

// Stats is optional. Counters cover queries for registered models only.
// A fallback consumes the same result set or delegates before execution.
type Stats struct {
	Typed    atomic.Uint64
	Fallback atomic.Uint64
}

// Model describes a model's generated bindings. Definitions can be reused
// when installing plugins on different connections.
type Model interface {
	build() (reflect.Type, scanner, error)
}

type scanner interface {
	accepts(*gorm.Statement) bool
	destinationSchema(*gorm.DB) *schema.Schema
	scan(*gorm.DB, *sql.Rows, *schema.Schema) bool
}

// Plugin holds immutable definitions. DBResolver can copy a gorm.Config and
// initialize its plugins again when opening a replica.
type Plugin struct {
	models []Model
	stats  *Stats
}

// Each callback registry owns independent schema bindings.
type registry struct {
	tables map[reflect.Type]scanner
	stats  *Stats
}

// New collects all model definitions before the plugin is installed.
func New(models ...Model) *Plugin {
	return &Plugin{models: append([]Model(nil), models...)}
}

// WithStats returns a copy that reports instrumentation to stats.
func (p Plugin) WithStats(stats *Stats) *Plugin {
	p.stats = stats
	return &p
}

// Name implements gorm.Plugin.
func (*Plugin) Name() string { return "typedscan" }

// Initialize refuses to displace a custom query callback. Other callbacks,
// including routing, policy filters and hooks, retain their normal positions.
func (p *Plugin) Initialize(db *gorm.DB) error {
	if len(p.models) == 0 {
		return errors.New("typedscan: no model definitions")
	}
	q := db.Callback().Query()
	current := q.Get("gorm:query")
	if current == nil || reflect.ValueOf(current).Pointer() != reflect.ValueOf(callbacks.Query).Pointer() {
		return errors.New("typedscan: expected the stock gorm:query callback")
	}
	tables := make(map[reflect.Type]scanner, len(p.models))
	for _, model := range p.models {
		if model == nil {
			return errors.New("typedscan: nil model")
		}
		typ, scan, err := model.build()
		if err != nil {
			return err
		}
		if _, ok := tables[typ]; ok {
			return fmt.Errorf("typedscan: duplicate model %s", typ)
		}
		tables[typ] = scan
	}
	r := &registry{tables: tables, stats: p.stats}
	return q.Replace("gorm:query", r.query)
}

// GORM 1.30 added Statement.Result. Do not replace its bookkeeping. Resolve
// the optional field once so the same package builds with older releases.
var resultIndex = func() int {
	f, ok := reflect.TypeOf(gorm.Statement{}).FieldByName("Result")
	if !ok {
		return -1
	}
	if len(f.Index) != 1 || f.Type.Kind() != reflect.Pointer {
		return -2
	}
	return f.Index[0]
}()

func hasResult(s *gorm.Statement) bool {
	if resultIndex == -1 {
		return false
	}
	return resultIndex < 0 || !reflect.ValueOf(s).Elem().Field(resultIndex).IsNil()
}

// For Model(&Entity{}).Find(&projection), GORM builds SQL against Entity
// but resolves returned fields against the destination. Require both types
// to be explicitly registered and never replace Statement.Schema.
func (p *registry) projection(db *gorm.DB) (scanner, *schema.Schema) {
	s := db.Statement
	if !s.ReflectValue.IsValid() {
		return nil, nil
	}
	target := s.ReflectValue.Type()
	if target.Kind() == reflect.Slice {
		target = target.Elem()
		if target.Kind() == reflect.Pointer {
			target = target.Elem()
		}
	}
	if target == s.Schema.ModelType {
		return nil, nil
	}
	t := p.tables[target]
	if t == nil || !t.accepts(s) {
		return nil, nil
	}
	return t, t.destinationSchema(db)
}

func (p *registry) query(db *gorm.DB) {
	s := db.Statement
	if db.Error != nil || db.DryRun || s.Schema == nil {
		callbacks.Query(db)
		return
	}
	table := p.tables[s.Schema.ModelType]
	if table == nil {
		callbacks.Query(db)
		return
	}
	target := s.Schema
	if !table.accepts(s) {
		table, target = p.projection(db)
	}
	if target == nil || len(s.Joins) != 0 || len(s.Preloads) != 0 || len(s.ColumnMapping) != 0 ||
		s.Schema.AfterFind || target.AfterFind || s.SQL.Len() != 0 || hasResult(s) {
		if p.stats != nil {
			p.stats.Fallback.Add(1)
		}
		callbacks.Query(db)
		return
	}

	callbacks.BuildQuerySQL(db)
	if db.Error != nil || db.DryRun {
		return
	}
	rows, err := s.ConnPool.QueryContext(s.Context, s.SQL.String(), s.Vars...)
	if err != nil {
		_ = db.AddError(err)
		return
	}
	defer func() { _ = db.AddError(rows.Close()) }()

	// A false result guarantees Next and Scan have not been called.
	if !table.scan(db, rows, target) {
		if p.stats != nil {
			p.stats.Fallback.Add(1)
		}
		gorm.Scan(rows, db, 0)
		return
	}
	if p.stats != nil {
		p.stats.Typed.Add(1)
	}
}
