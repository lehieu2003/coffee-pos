package order

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
)

// pricedQuote là báo giá, kèm ID của size và tùy chọn để lưu vào đơn. variants cùng thứ tự với Lines, modifiers cùng thứ tự
// với Lines[i].Modifiers.
type pricedQuote struct {
	Quote
	variants  []uuid.UUID
	modifiers [][]uuid.UUID
}

func variantIDs(lines []LineInput) []uuid.UUID {
	ids := make([]uuid.UUID, len(lines))
	for i, line := range lines {
		ids[i] = line.VariantID
	}
	return ids
}

// lockMenu giữ menu của các dòng không đổi đến hết tx, để giá đã kiểm tra là giá được lưu. FOR SHARE nên các máy bán cùng
// món không chờ nhau. Mọi việc sửa món, size, tùy chọn hay danh mục đều khóa dòng products, modifier_groups hoặc categories trước
// (xem package menu), và chỉ một dòng, nên khóa theo thứ tự id ở đây không gây deadlock.
//
// Mỗi bảng một câu lệnh: danh mục và nhóm của món chỉ chắc chắn sau khi đã khóa món.
func lockMenu(ctx context.Context, tx pgx.Tx, lines []LineInput) error {
	for _, query := range []string{
		`SELECT id FROM products WHERE id IN (SELECT product_id FROM product_variants WHERE id = ANY($1))
			ORDER BY id FOR SHARE`,
		`SELECT id FROM categories WHERE id IN (SELECT p.category_id FROM products p JOIN product_variants v ON v.product_id = p.id
			WHERE v.id = ANY($1)) ORDER BY id FOR SHARE`,
		`SELECT id FROM modifier_groups WHERE id IN (SELECT l.modifier_group_id
			FROM product_modifier_groups l JOIN product_variants v ON v.product_id = l.product_id
			WHERE v.id = ANY($1)) ORDER BY id FOR SHARE`,
	} {
		if _, err := tx.Exec(ctx, query, variantIDs(lines)); err != nil {
			return err
		}
	}
	return nil
}

type menuVariant struct {
	product                        uuid.UUID
	productName, name              string
	price                          int64
	active, productActive, soldOut bool // productActive gồm cả danh mục
}

type menuModifier struct {
	id              uuid.UUID
	name            string
	price           int64
	active, soldOut bool
}

type menuGroup struct {
	name      string
	min, max  int
	active    bool
	modifiers []menuModifier // những tùy chọn có trong yêu cầu, ở dòng nào cũng được; xếp theo thứ tự trong nhóm
}

// priceLines kiểm tra và tính tiền các dòng. Các truy vấn phải thấy cùng một bản menu: gọi trong tx REPEATABLE READ,
// hoặc sau lockMenu.
func priceLines(ctx context.Context, tx pgx.Tx, lines []LineInput) (pricedQuote, error) {
	variants, groups, err := readMenu(ctx, tx, lines)
	if err != nil {
		return pricedQuote{}, err
	}
	result := pricedQuote{Quote: Quote{Lines: make([]Line, len(lines))}, modifiers: make([][]uuid.UUID, len(lines)), variants: variantIDs(lines)}
	priced := make([]PricedLine, len(lines))
	for i, in := range lines {
		field := fmt.Sprintf("lines[%d]", i)
		variant, ok := variants[in.VariantID]
		if !ok {
			return pricedQuote{}, invalid(field+".variant_id", "Món này không tồn tại")
		}
		chosen, err := choose(in, variant, groups[variant.product], field)
		if err != nil {
			return pricedQuote{}, err
		}
		result.Lines[i] = Line{
			ProductName: variant.productName, VariantName: variant.name, Quantity: in.Quantity, Note: in.Note, Modifiers: chosen.modifiers,
		}
		result.modifiers[i] = chosen.ids
		priced[i] = PricedLine{Price: variant.price, Quantity: in.Quantity}
		for _, m := range chosen.modifiers {
			priced[i].Modifiers = append(priced[i].Modifiers, m.Price)
		}
	}

	totals := Price(priced)
	result.Subtotal, result.Discount, result.Total = totals.Subtotal, totals.Discount, totals.Total
	for i, t := range totals.Lines {
		line := &result.Lines[i]
		line.UnitPrice, line.Discount, line.Total = t.UnitPrice, t.Discount, t.Total
	}
	return result, nil
}

type choice struct {
	modifiers []Modifier
	ids       []uuid.UUID
}

// choose kiểm tra một dòng và xếp tùy chọn theo thứ tự nhóm của món. Dữ liệu sai được báo trước món hết hàng, rồi mới đến
// số lượng tùy chọn, vì tùy chọn vừa ngừng dùng cũng làm số lượng sai.
func choose(in LineInput, variant menuVariant, groups []menuGroup, field string) (choice, error) {
	wanted := map[uuid.UUID]bool{}
	for _, id := range in.ModifierIDs {
		// Hợp đồng so theo chuỗi, nên không bắt được ID chỉ khác hoa thường.
		if wanted[id] {
			return choice{}, invalid(field+".modifier_ids", "Có tùy chọn bị trùng")
		}
		wanted[id] = true
	}
	result := choice{modifiers: []Modifier{}}
	unavailable, countWrong := "", ""
	switch {
	case !variant.productActive:
		unavailable = variant.productName + " đã ngừng bán"
	case variant.soldOut:
		unavailable = variant.productName + " đã hết hàng"
	case !variant.active:
		unavailable = variant.productName + " size " + variant.name + " đã ngừng bán"
	}
	for _, group := range groups {
		n := 0
		for _, m := range group.modifiers {
			if !wanted[m.id] {
				continue
			}
			n++
			switch {
			case unavailable != "":
			case !group.active || !m.active:
				unavailable = m.name + " của món " + variant.productName + " đã ngừng dùng"
			case m.soldOut:
				unavailable = m.name + " của món " + variant.productName + " đã hết hàng"
			}
			result.ids = append(result.ids, m.id)
			result.modifiers = append(result.modifiers, Modifier{GroupName: group.name, Name: m.name, Price: m.price})
		}
		if countWrong == "" && group.active && (n < group.min || n > group.max) {
			countWrong = fmt.Sprintf("%s: cần chọn từ %d đến %d mục trong nhóm %s", variant.productName, group.min, group.max, group.name)
		}
	}
	switch {
	case len(result.ids) != len(wanted):
		return choice{}, invalid(field+".modifier_ids", "Có tùy chọn không tồn tại hoặc không thuộc món "+variant.productName)
	case unavailable != "":
		return choice{}, conflict(apierr.CodeItemUnavailable, field, unavailable)
	case countWrong != "":
		return choice{}, invalid(field+".modifier_ids", countWrong)
	}
	return result, nil
}

// readMenu đọc các size được gửi lên, và các nhóm của từng món theo thứ tự hiển thị.
func readMenu(ctx context.Context, tx pgx.Tx, lines []LineInput) (map[uuid.UUID]menuVariant, map[uuid.UUID][]menuGroup, error) {
	variants, groups := map[uuid.UUID]menuVariant{}, map[uuid.UUID][]menuGroup{}
	var (
		id uuid.UUID
		v  menuVariant
	)
	rows, err := tx.Query(ctx, `SELECT v.id, p.id, p.name, v.name, v.price, v.active, p.active AND c.active, p.sold_out
		FROM product_variants v JOIN products p ON p.id = v.product_id JOIN categories c ON c.id = p.category_id
		WHERE v.id = ANY($1)`, variantIDs(lines))
	if err != nil {
		return nil, nil, err
	}
	_, err = pgx.ForEachRow(rows, []any{&id, &v.product, &v.productName, &v.name, &v.price, &v.active, &v.productActive, &v.soldOut},
		func() error {
			variants[id] = v
			return nil
		})
	if err != nil {
		return nil, nil, err
	}

	var products, modifiers []uuid.UUID
	for _, v := range variants {
		products = append(products, v.product)
	}
	for _, line := range lines {
		modifiers = append(modifiers, line.ModifierIDs...)
	}
	// Cả nhóm không được chọn gì cũng cần, để kiểm tra min_select.
	rows, err = tx.Query(ctx, `SELECT l.product_id, g.id, g.name, g.min_select, g.max_select, g.active,
			m.id, coalesce(m.name, ''), coalesce(m.price, 0), coalesce(m.active, false), coalesce(m.sold_out, false)
		FROM product_modifier_groups l JOIN modifier_groups g ON g.id = l.modifier_group_id
			LEFT JOIN modifiers m ON m.group_id = g.id AND m.id = ANY($2)
		WHERE l.product_id = ANY($1)
		ORDER BY l.product_id, l.position, m.position, m.name COLLATE "vi-x-icu", m.id`, products, modifiers)
	if err != nil {
		return nil, nil, err
	}
	var (
		product, group, lastProduct, lastGroup uuid.UUID
		g                                      menuGroup
		modifier                               *uuid.UUID
		m                                      menuModifier
	)
	_, err = pgx.ForEachRow(rows, []any{
		&product, &group, &g.name, &g.min, &g.max, &g.active, &modifier, &m.name, &m.price, &m.active, &m.soldOut,
	}, func() error {
		if product != lastProduct || group != lastGroup {
			groups[product] = append(groups[product], g)
			lastProduct, lastGroup = product, group
		}
		if modifier != nil {
			m.id = *modifier
			last := &groups[product][len(groups[product])-1]
			last.modifiers = append(last.modifiers, m)
		}
		return nil
	})
	return variants, groups, err
}
