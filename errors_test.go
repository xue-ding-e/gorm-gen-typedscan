package typedscan_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"

	"gorm.io/gorm"

	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
)

// The connector only supplies the row stream. GORM still builds the statement,
// and the real database/sql conversion and Close paths run in each test.
type rowSource struct {
	names             []string
	values            []driver.Value
	nextErr, closeErr error
	queries, closes   int
}

func (s *rowSource) Connect(context.Context) (driver.Conn, error) { return &sourceConn{s}, nil }
func (s *rowSource) Driver() driver.Driver                        { return s }
func (s *rowSource) Open(string) (driver.Conn, error)             { return &sourceConn{s}, nil }

type sourceConn struct{ s *rowSource }

func (*sourceConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (*sourceConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }
func (*sourceConn) Close() error                        { return nil }
func (c *sourceConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	c.s.queries++
	return &sourceRows{s: c.s}, nil
}

type sourceRows struct {
	s    *rowSource
	sent bool
}

func (r *sourceRows) Columns() []string { return r.s.names }
func (r *sourceRows) Close() error      { r.s.closes++; return r.s.closeErr }
func (r *sourceRows) Next(dst []driver.Value) error {
	if !r.sent && r.s.values != nil {
		r.sent = true
		copy(dst, r.s.values)
		return nil
	}
	if r.s.nextErr != nil {
		return r.s.nextErr
	}
	return io.EOF
}

func TestCursorErrorsAndNoReplay(t *testing.T) {
	sentinel := errors.New("fixture cursor failure")
	for _, tc := range []struct {
		name     string
		source   rowSource
		one      bool
		wantRows int64
		fallback uint64
	}{
		{"close", rowSource{names: []string{"id"}, values: []driver.Value{int64(1)}, closeErr: sentinel}, true, 1, 0},
		{"before first row", rowSource{names: []string{"id"}, nextErr: sentinel}, true, 0, 0},
		{"after first row", rowSource{names: []string{"id"}, values: []driver.Value{int64(1)}, nextErr: sentinel}, false, 1, 0},
		{"unknown column", rowSource{names: []string{"id", "extra"}, values: []driver.Value{int64(1), "extra"}, nextErr: sentinel}, false, 1, 1},
		{"duplicate", rowSource{names: []string{"id", "id"}, values: []driver.Value{int64(1), int64(2)}, nextErr: sentinel}, false, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := database(t)
			stats := install(t, db)
			pool := sql.OpenDB(&tc.source)
			t.Cleanup(func() { check(t, pool.Close()) })
			db.Statement.ConnPool = pool
			var tx *gorm.DB
			if tc.one {
				tx = db.Take(&model.Record{})
			} else {
				tx = db.Find(&[]*model.Record{})
			}
			if !errors.Is(tx.Error, sentinel) || tx.RowsAffected != tc.wantRows || tc.source.queries != 1 || tc.source.closes != 1 || stats.Fallback.Load() != tc.fallback {
				t.Fatalf("err=%v rows=%d queries=%d closes=%d fallback=%d", tx.Error, tx.RowsAffected, tc.source.queries, tc.source.closes, stats.Fallback.Load())
			}
		})
	}
}
