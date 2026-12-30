package typedscan

import (
	"database/sql"
	"fmt"
	"reflect"
	"sync/atomic"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type definition[T any] struct {
	paths []string
	bind  func(*T, int) any
}

// For is the entry point for generated code. The paths are Go selectors,
// not SQL identifiers. The binder returns a scan destination for that field.
func For[T any](paths []string, bind func(*T, int) any) Model {
	return definition[T]{append([]string(nil), paths...), bind}
}

func (d definition[T]) build() (reflect.Type, scanner, error) {
	typ := reflect.TypeFor[T]()
	if typ.Kind() != reflect.Struct || d.bind == nil || reflect.PointerTo(typ).Implements(reflect.TypeFor[sql.Scanner]()) {
		return nil, nil, fmt.Errorf("typedscan: invalid binding for %s", typ)
	}
	return typ, &table[T]{definition: d}, nil
}

type table[T any] struct {
	definition[T]
	columns     atomic.Pointer[bindings]
	destination atomic.Pointer[schema.Schema]
}

type bindings struct {
	schema *schema.Schema
	index  map[string]int
}

// Cache a single schema per plugin and type. Never retain a statement,
// result, projection, transaction or request context.
func (t *table[T]) resolve(s *schema.Schema) *bindings {
	if current := t.columns.Load(); current != nil {
		if current.schema != s {
			return nil
		}
		return current
	}
	b := &bindings{schema: s, index: make(map[string]int, len(t.paths))}
	for i, path := range t.paths {
		f := s.FieldsByBindName[path]
		if f == nil || f.DBName == "" || f.Serializer != nil || !f.Readable || s.FieldsByDBName[f.DBName] != f {
			continue
		}
		b.index[f.DBName] = i
	}
	t.columns.CompareAndSwap(nil, b)
	return b
}

func (t *table[T]) destinationSchema(db *gorm.DB) *schema.Schema {
	if s := t.destination.Load(); s != nil {
		return s
	}
	stmt := gorm.Statement{DB: db}
	if err := stmt.Parse(new(T)); err != nil {
		return nil
	}
	t.destination.CompareAndSwap(nil, stmt.Schema)
	return stmt.Schema
}

func (t *table[T]) accepts(s *gorm.Statement) bool {
	v := s.ReflectValue
	if !v.CanAddr() || !v.CanSet() {
		return false
	}
	switch dest := s.Dest.(type) {
	case *T:
		return dest != nil && v.Addr().Interface() == dest && v.IsZero()
	case *[]*T:
		return dest != nil && v.Addr().Interface() == dest
	case *[]T:
		return dest != nil && v.Addr().Interface() == dest
	}
	return false
}

// Resolve all fields before advancing the cursor. Aliases, duplicate
// columns, serializers and unknown fields go back to GORM on the same rows.
func (t *table[T]) projection(s *schema.Schema, names []string, dst []int) bool {
	b := t.resolve(s)
	if b == nil || len(names) == 0 || len(names) > len(b.index) {
		return false
	}
	var small [4]uint64
	seen := small[:]
	if len(t.paths) > len(small)*64 {
		seen = make([]uint64, (len(t.paths)+63)/64)
	}
	for i, name := range names {
		id, ok := b.index[name]
		if !ok {
			return false
		}
		mask := uint64(1) << uint(id%64)
		if seen[id/64]&mask != 0 {
			return false
		}
		seen[id/64] |= mask
		dst[i] = id
	}
	return true
}

func (t *table[T]) scan(db *gorm.DB, rows *sql.Rows, target *schema.Schema) bool {
	names, err := rows.Columns()
	if err != nil {
		_ = db.AddError(err)
		return true
	}
	var small [16]int
	ids := small[:]
	if len(names) > len(small) {
		ids = make([]int, len(names))
	}
	ids = ids[:len(names)]
	if !t.projection(target, names, ids) {
		return false
	}

	db.RowsAffected = 0
	// Keep the common projection's argument list on the stack. The names and
	// arguments live only for this cursor, including when the query is empty.
	var local [16]any
	args := local[:]
	if len(ids) > len(local) {
		args = make([]any, len(ids))
	}
	args = args[:len(ids)]
	switch dest := db.Statement.Dest.(type) {
	case *T:
		if rows.Next() {
			t.scanRow(db, rows, dest, ids, args)
		}
	case *[]*T:
		result := reset(*dest)
		for rows.Next() {
			next := new(T)
			t.scanRow(db, rows, next, ids, args)
			result = append(result, next)
		}
		*dest = result
	case *[]T:
		result := reset(*dest)
		for rows.Next() {
			result = append(result, *new(T))
			t.scanRow(db, rows, &result[len(result)-1], ids, args)
		}
		*dest = result
	default:
		return false
	}
	if err := rows.Err(); err != nil && err != db.Error {
		_ = db.AddError(err)
	}
	if db.RowsAffected == 0 && db.Statement.RaiseErrorOnNotFound && db.Error == nil {
		_ = db.AddError(gorm.ErrRecordNotFound)
	}
	return true
}

func reset[T any](rows []T) []T {
	if cap(rows) == 0 {
		return make([]T, 0, 20)
	}
	return rows[:0]
}

func (t *table[T]) scanRow(db *gorm.DB, rows *sql.Rows, dest *T, ids []int, args []any) {
	for i, id := range ids {
		args[i] = t.bind(dest, id)
	}
	db.RowsAffected++
	_ = db.AddError(rows.Scan(args...))
}
