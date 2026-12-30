package typedscan_test

import (
	"reflect"
	"testing"

	"github.com/xue-ding-e/gorm-gen-typedscan"
)

type widthRow struct {
	A, B, C, D, E, F, G, H, I, J, K, L, M, N, O, P, Q int
}

func TestProjectionWidth(t *testing.T) {
	db := database(t)
	check(t, db.AutoMigrate(&widthRow{}))
	records := []widthRow{
		{A: 1, B: 2, O: 15, P: 16, Q: 17},
		{A: 2, B: 4, O: 30, P: 32, Q: 34},
	}
	check(t, db.Create(&records).Error)

	paths := []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q"}
	model := typedscan.For(paths, func(row *widthRow, i int) any {
		fields := [...]*int{&row.A, &row.B, &row.C, &row.D, &row.E, &row.F, &row.G, &row.H, &row.I, &row.J, &row.K, &row.L, &row.M, &row.N, &row.O, &row.P, &row.Q}
		return (*typedscan.Int)(fields[i])
	})
	stats := new(typedscan.Stats)
	check(t, db.Use(typedscan.New(model).WithStats(stats)))

	for _, width := range []int{15, 16, 17} {
		var rows []widthRow
		check(t, db.Select(paths[:width]).Order("a").Find(&rows).Error)
		expected := append([]widthRow(nil), records...)
		for i := range expected {
			if width < 17 {
				expected[i].Q = 0
			}
			if width < 16 {
				expected[i].P = 0
			}
		}
		if !reflect.DeepEqual(rows, expected) {
			t.Fatalf("width %d: got %+v, want %+v", width, rows, expected)
		}
	}
	if stats.Typed.Load() != 3 || stats.Fallback.Load() != 0 {
		t.Fatalf("typed=%d fallback=%d", stats.Typed.Load(), stats.Fallback.Load())
	}
}
