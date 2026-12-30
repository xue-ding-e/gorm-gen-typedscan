package typedscan

import (
	"database/sql"
	"time"
)

// SQL NULL leaves a freshly allocated non-pointer field at its zero value.
// For conversions outside the common driver representations, let database/sql
// implement parsing and range errors. In particular, never truncate integers.
func convert[T any](dst *T, src any) error {
	if src == nil {
		return nil
	}
	var n sql.Null[T]
	if err := n.Scan(src); err != nil {
		return err
	}
	*dst = n.V
	return nil
}

func signed[T int | int8 | int16 | int32 | int64](dst *T, src any) error {
	if n, ok := src.(int64); ok && int64(T(n)) == n {
		*dst = T(n)
		return nil
	}
	return convert(dst, src)
}

func unsigned[T uint | uint8 | uint16 | uint32 | uint64](dst *T, src any) error {
	if n, ok := src.(int64); ok && n >= 0 && uint64(T(n)) == uint64(n) {
		*dst = T(n)
		return nil
	}
	return convert(dst, src)
}

// Int scans a int field without changing its model type.
type Int int

func (v *Int) Scan(src any) error {
	return signed((*int)(v), src)
}

// Int8 scans a int8 field without changing its model type.
type Int8 int8

func (v *Int8) Scan(src any) error {
	return signed((*int8)(v), src)
}

// Int16 scans a int16 field without changing its model type.
type Int16 int16

func (v *Int16) Scan(src any) error {
	return signed((*int16)(v), src)
}

// Int32 scans a int32 field without changing its model type.
type Int32 int32

func (v *Int32) Scan(src any) error {
	return signed((*int32)(v), src)
}

// Int64 scans a int64 field without changing its model type.
type Int64 int64

func (v *Int64) Scan(src any) error {
	return signed((*int64)(v), src)
}

// Uint scans a uint field without changing its model type.
type Uint uint

func (v *Uint) Scan(src any) error {
	return unsigned((*uint)(v), src)
}

// Uint8 scans a uint8 field without changing its model type.
type Uint8 uint8

func (v *Uint8) Scan(src any) error {
	return unsigned((*uint8)(v), src)
}

// Uint16 scans a uint16 field without changing its model type.
type Uint16 uint16

func (v *Uint16) Scan(src any) error {
	return unsigned((*uint16)(v), src)
}

// Uint32 scans a uint32 field without changing its model type.
type Uint32 uint32

func (v *Uint32) Scan(src any) error {
	return unsigned((*uint32)(v), src)
}

// Uint64 scans a uint64 field without changing its model type.
type Uint64 uint64

func (v *Uint64) Scan(src any) error {
	return unsigned((*uint64)(v), src)
}

// Float32 scans a float32 field without changing its model type.
type Float32 float32

func (v *Float32) Scan(src any) error {
	return convert((*float32)(v), src)
}

// Float64 scans a float64 field without changing its model type.
type Float64 float64

func (v *Float64) Scan(src any) error {
	if x, ok := src.(float64); ok {
		*v = Float64(x)
		return nil
	}
	return convert((*float64)(v), src)
}

// String scans a string field without changing its model type.
type String string

func (v *String) Scan(src any) error {
	if x, ok := src.(string); ok {
		*v = String(x)
		return nil
	}
	return convert((*string)(v), src)
}

// Bool scans a bool field without changing its model type.
type Bool bool

func (v *Bool) Scan(src any) error {
	if x, ok := src.(bool); ok {
		*v = Bool(x)
		return nil
	}
	return convert((*bool)(v), src)
}

// Time scans a time.Time field without changing its model type.
type Time time.Time

func (v *Time) Scan(src any) error {
	if x, ok := src.(time.Time); ok {
		*v = Time(x)
		return nil
	}
	return convert((*time.Time)(v), src)
}

// Bytes scans a []byte field without changing its model type.
type Bytes []byte

func (v *Bytes) Scan(src any) error {
	return convert((*[]byte)(v), src)
}
