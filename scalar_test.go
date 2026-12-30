package typedscan_test

import (
	"database/sql"
	"math"
	"testing"

	"github.com/xue-ding-e/gorm-gen-typedscan"
)

type valueScanner struct {
	calls int
	src   any
}

func (v *valueScanner) Scan(src any) error { v.calls++; v.src = src; return nil }

func TestNullableConversions(t *testing.T) {
	var value valueScanner
	s := typedscan.NonNull(&value)
	check(t, s.Scan(nil))
	if value.calls != 0 {
		t.Fatal("unexpected Scan(nil)")
	}
	check(t, s.Scan("value"))
	if value.calls != 1 || value.src != "value" {
		t.Fatal(value)
	}
	var other *valueScanner
	p := typedscan.Optional(&other)
	check(t, p.Scan(nil))
	if other != nil {
		t.Fatal(other)
	}
	check(t, p.Scan(int64(13)))
	if other.calls != 1 || other.src != int64(13) {
		t.Fatal(other)
	}
	var data *[]byte
	buf := []byte("test")
	check(t, typedscan.Optional(&data).Scan(buf))
	buf[0] = 'x'
	if string(*data) != "test" {
		t.Fatal("retained a borrowed buffer")
	}
}

func TestIntegerBounds(t *testing.T) {
	for _, tc := range []struct {
		scanner   sql.Scanner
		good, bad int64
	}{
		{new(typedscan.Int8), math.MaxInt8, math.MaxInt8 + 1},
		{new(typedscan.Int16), math.MinInt16, math.MinInt16 - 1},
		{new(typedscan.Uint8), math.MaxUint8, math.MaxUint8 + 1},
		{new(typedscan.Uint32), math.MaxUint32, math.MaxUint32 + 1},
		{new(typedscan.Uint64), math.MaxInt64, -1},
		{typedscan.Optional(new(*uint)), 0, -1},
	} {
		check(t, tc.scanner.Scan(tc.good))
		if err := tc.scanner.Scan(tc.bad); err == nil {
			t.Errorf("accepted %d", tc.bad)
		}
		check(t, tc.scanner.Scan(nil))
	}
}
