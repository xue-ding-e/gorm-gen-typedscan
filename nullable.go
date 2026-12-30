package typedscan

import (
	"database/sql"
)

// Optional lets database/sql bind a nullable field while generated code
// allocates the pointed-to value. No target is allocated for SQL NULL.
func Optional[T any](dst **T) sql.Scanner { return optional[T]{dst} }

type optional[T any] struct{ dst **T }

func (p optional[T]) Scan(src any) error {
	if src == nil {
		*p.dst = nil
		return nil
	}
	v := new(T)
	*p.dst = v
	if scanner, ok := any(v).(sql.Scanner); ok {
		return scanner.Scan(src)
	}
	if x, ok := src.(T); ok {
		if _, bytes := src.([]byte); !bytes {
			*v = x
			return nil
		}
	}
	switch d := any(v).(type) {
	case *uint:
		return unsigned(d, src)
	case *uint64:
		return unsigned(d, src)
	case *int:
		return signed(d, src)
	}
	return convert(v, src)
}

// NonNull preserves the behavior of GORM's pointer-to-pointer scanner for
// a custom non-pointer field. SQL NULL leaves the fresh field untouched.
func NonNull(dst sql.Scanner) sql.Scanner { return nonNull{dst} }

type nonNull struct{ dst sql.Scanner }

func (n nonNull) Scan(src any) error {
	if src == nil {
		return nil
	}
	return n.dst.Scan(src)
}
