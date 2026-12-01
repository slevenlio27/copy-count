package summary

import (
	"testing"
	"time"

	"github.com/slevenlio27/copy-count/internal/store"
)

func i64(v int64) *int64 { return &v }

func TestDelta(t *testing.T) {
	cases := []struct {
		name string
		base *int64
		vals []*int64
		want *int64
	}{
		{"sin datos", nil, nil, nil},
		{"primera lectura sin base", nil, []*int64{i64(100)}, i64(0)},
		{"con base", i64(100), []*int64{i64(110), i64(130)}, i64(30)},
		{"reinicio del contador", i64(1000), []*int64{i64(1010), i64(5)}, i64(15)},
		{"huecos nil", i64(10), []*int64{nil, i64(12), nil}, i64(2)},
	}
	for _, c := range cases {
		got := Delta(c.base, c.vals)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestDay(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, _ := st.AddPrinter(store.Printer{Name: "Oficina", Mode: "manual"})
	loc := time.UTC
	d1 := time.Date(2026, 3, 10, 9, 0, 0, 0, loc)
	add := func(ts time.Time, tot, col, mono int64) {
		if err := st.AddReading(store.Reading{PrinterID: id, TS: ts.Unix(), Total: i64(tot), Color: i64(col), Mono: i64(mono), Source: "manual"}); err != nil {
			t.Fatal(err)
		}
	}
	add(d1, 1000, 100, 900)
	add(d1.Add(8*time.Hour), 1050, 120, 930)
	add(d1.AddDate(0, 0, 1).Add(8*time.Hour), 1080, 125, 955)

	rows, err := Day(st, d1.AddDate(0, 0, 1))
	if err != nil || len(rows) != 1 {
		t.Fatalf("%v %v", rows, err)
	}
	r := rows[0]
	if *r.Total != 30 || *r.Color != 5 || *r.Mono != 25 {
		t.Fatalf("día 2: %d/%d/%d", *r.Total, *r.Color, *r.Mono)
	}
	rows, _ = Day(st, d1)
	if *rows[0].Total != 50 || *rows[0].Color != 20 || *rows[0].Mono != 30 {
		t.Fatalf("día 1: %d/%d/%d", *rows[0].Total, *rows[0].Color, *rows[0].Mono)
	}
}
