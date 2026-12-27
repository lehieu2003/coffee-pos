package order

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

func TestPrice(t *testing.T) {
	t.Parallel()
	got := Price([]PricedLine{
		{Price: 45000, Modifiers: []int64{5000, 7000}, Quantity: 2},
		{Price: 30000, Quantity: 1},
		{Price: 0, Modifiers: []int64{0}, Quantity: 99},
	})
	want := Totals{
		Lines: []LineTotals{
			{UnitPrice: 57000, Total: 114000},
			{UnitPrice: 30000, Total: 30000},
			{},
		},
		Subtotal: 144000, Total: 144000,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Price = %+v, cần %+v", got, want)
	}
	if free := Price([]PricedLine{{Quantity: 3}}); free.Total != 0 || len(free.Lines) != 1 {
		t.Errorf("đơn 0đ = %+v", free)
	}
}

// Đơn lớn nhất mà hợp đồng cho phép vẫn nằm trong giới hạn 100.000.000.000.000 của schema.
func TestPriceLargestOrder(t *testing.T) {
	t.Parallel()
	line := PricedLine{Price: 100_000_000, Modifiers: slices.Repeat([]int64{100_000_000}, 100), Quantity: 99}
	got := Price(slices.Repeat([]PricedLine{line}, 50))
	if want := int64(49_995_000_000_000); got.Total != want || got.Subtotal != want || got.Lines[0].UnitPrice != 10_100_000_000 {
		t.Errorf("tổng = %d, cần %d", got.Total, want)
	}
}

func FuzzPrice(f *testing.F) {
	f.Add(int64(45000), int64(5000), uint8(2), int64(100_000_000), uint8(99), uint8(50))
	f.Add(int64(0), int64(0), uint8(0), int64(1), uint8(1), uint8(1))
	f.Fuzz(func(t *testing.T, price, modifier int64, quantity uint8, otherPrice int64, otherQuantity, n uint8) {
		clamp := func(v int64) int64 { return int64(uint64(v) % 100_000_001) } //nolint:gosec // chỉ cần một giá hợp lệ
		var lines []PricedLine
		for i := range int(n%50) + 1 {
			line := PricedLine{Price: clamp(price), Quantity: int32(quantity%99) + 1}
			if i%2 == 1 {
				line = PricedLine{Price: clamp(otherPrice), Quantity: int32(otherQuantity%99) + 1}
			}
			line.Modifiers = slices.Repeat([]int64{clamp(modifier)}, i*2)
			lines = append(lines, line)
		}
		got := Price(lines)
		if len(got.Lines) != len(lines) {
			t.Fatalf("có %d dòng, cần %d", len(got.Lines), len(lines))
		}
		var sum int64
		for i, l := range got.Lines {
			if l.Total != l.UnitPrice*int64(lines[i].Quantity)-l.Discount || l.Total < 0 || l.UnitPrice < lines[i].Price {
				t.Fatalf("dòng %d sai: %+v từ %+v", i, l, lines[i])
			}
			sum += l.Total
		}
		if sum != got.Total || got.Total != got.Subtotal-got.Discount || got.Total < 0 || got.Total > math.MaxInt64/2 {
			t.Fatalf("tổng các dòng %d, đơn %+v", sum, got)
		}
	})
}
