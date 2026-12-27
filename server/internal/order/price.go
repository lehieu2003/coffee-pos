package order

// PricedLine là giá theo menu của một dòng.
type PricedLine struct {
	Price     int64   // giá size
	Modifiers []int64 // giá từng tùy chọn đã chọn
	Quantity  int32
}

// LineTotals là tiền của một dòng.
type LineTotals struct {
	UnitPrice int64 // đã gồm tùy chọn
	Discount  int64
	Total     int64
}

// Totals là tiền của cả đơn. Lines cùng thứ tự với đầu vào.
type Totals struct {
	Lines    []LineTotals
	Subtotal int64
	Discount int64
	Total    int64
}

// Price tính tiền từng dòng và cả đơn. Trong giới hạn của hợp đồng, phép tính không tràn số.
func Price(lines []PricedLine) Totals {
	totals := Totals{Lines: make([]LineTotals, len(lines))}
	for i, line := range lines {
		unit := line.Price
		for _, price := range line.Modifiers {
			unit += price
		}
		gross := unit * int64(line.Quantity)
		l := LineTotals{UnitPrice: unit}
		l.Total = gross - l.Discount
		totals.Lines[i] = l
		totals.Subtotal += gross
		totals.Discount += l.Discount
	}
	totals.Total = totals.Subtotal - totals.Discount
	return totals
}
