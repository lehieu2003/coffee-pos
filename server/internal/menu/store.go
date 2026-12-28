package menu

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/db"
)

func invalid(field, message string) error {
	return apierr.Error{Status: http.StatusBadRequest, Code: apierr.CodeInvalidRequest, Message: message, Field: field}
}

func duplicate(field, message string) error {
	return apierr.Error{Status: http.StatusConflict, Code: apierr.CodeDuplicateName, Message: message, Field: field}
}

func notFound(what string) error {
	return apierr.Error{Status: http.StatusNotFound, Code: apierr.CodeNotFound, Message: "Không tìm thấy " + what}
}

func versionConflict(what string) error {
	return apierr.Error{
		Status: http.StatusConflict, Code: apierr.CodeVersionConflict,
		Message: what + " này vừa được người khác sửa, hãy tải lại rồi sửa tiếp",
	}
}

// write chạy fn trong một transaction. Nếu PostgreSQL hủy transaction vì deadlock, như khi hai món đổi tên cho nhau
// cùng lúc, thì chạy lại; vì vậy fn phải chạy lại được từ đầu.
func (s *Service) write(ctx context.Context, fn func(pgx.Tx) error) error {
	for attempt := 1; ; attempt++ {
		err := db.InTx(ctx, s.pool, fn)
		var pgErr *pgconn.PgError
		if attempt == 3 || !errors.As(err, &pgErr) || pgErr.Code != "40P01" {
			return err
		}
	}
}

// explain đổi lỗi ràng buộc của PostgreSQL sang lỗi của hợp đồng. Dựa vào ràng buộc thay vì kiểm tra trước, nên hai
// yêu cầu đến cùng lúc cũng nhận đúng mã. nameQuery đọc active của mục đang giữ tên đó; nó chạy sau khi
// transaction đã bị hủy.
func (s *Service) explain(ctx context.Context, err error, what, nameQuery string, args ...any) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.ConstraintName {
	case "categories_name_key", "products_name_key", "modifier_groups_name_key":
		active := true
		if err := s.pool.QueryRow(ctx, nameQuery, args...).Scan(&active); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !active {
			return duplicate("name", what+" trùng tên với một mục đang ngừng dùng")
		}
		return duplicate("name", what+" trùng tên với mục đã có")
	case "product_variants_name_key":
		return duplicate("variants", "Có size trùng tên")
	case "modifiers_name_key":
		return duplicate("modifiers", "Có tùy chọn trùng tên")
	case "products_category_id_fkey":
		return invalid("category_id", "Danh mục không tồn tại")
	case "product_modifier_groups_modifier_group_id_fkey":
		return invalid("modifier_group_ids", "Có nhóm tùy chọn không tồn tại")
	}
	return err
}

// lock khóa dòng có id đến hết transaction. Mọi thay đổi của món hoặc nhóm, kể cả size, tùy chọn và sold_out,
// đều khóa dòng này trước, nên chúng chạy lần lượt. Phải đọc dữ liệu bằng câu lệnh sau đó, để thấy bản mới nhất.
func lock(ctx context.Context, tx pgx.Tx, query, what string, id uuid.UUID) error {
	var locked uuid.UUID
	err := tx.QueryRow(ctx, query, id).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound(what)
	}
	return err
}

const (
	lockCategory      = "SELECT id FROM categories WHERE id = $1 FOR NO KEY UPDATE"
	lockProduct       = "SELECT id FROM products WHERE id = $1 FOR NO KEY UPDATE"
	lockGroup         = "SELECT id FROM modifier_groups WHERE id = $1 FOR NO KEY UPDATE"
	lockModifierGroup = `SELECT id FROM modifier_groups
		WHERE id = (SELECT group_id FROM modifiers WHERE id = $1) FOR NO KEY UPDATE`
)

// Các câu đọc nhận $1 là có lấy mục ngừng dùng không, và $2 là ID của một mục, hoặc NULL để lấy tất cả.
// Tên xếp theo bảng chữ cái tiếng Việt, không phụ thuộc locale của database.
const (
	selectCategories = `SELECT id, name, position, active, version FROM categories
		WHERE ($1 OR active) AND ($2::uuid IS NULL OR id = $2)
		ORDER BY position, name COLLATE "vi-x-icu", id`
	selectProducts = `SELECT p.id, p.category_id, p.name, p.description, p.position, p.active, p.sold_out, p.version, i.id
		FROM products p JOIN categories c ON c.id = p.category_id LEFT JOIN product_images i ON i.product_id = p.id
		WHERE ($1 OR (p.active AND c.active)) AND ($2::uuid IS NULL OR p.id = $2)
		ORDER BY p.position, p.name COLLATE "vi-x-icu", p.id`
	selectVariants = `SELECT product_id, id, name, price, position, active FROM product_variants
		WHERE ($1 OR active) AND ($2::uuid IS NULL OR product_id = $2)
		ORDER BY position, name COLLATE "vi-x-icu", id`
	selectProductGroups = `SELECT l.product_id, l.modifier_group_id
		FROM product_modifier_groups l JOIN modifier_groups g ON g.id = l.modifier_group_id
		WHERE ($1 OR g.active) AND ($2::uuid IS NULL OR l.product_id = $2)
		ORDER BY l.product_id, l.position`
	selectGroups = `SELECT id, name, min_select, max_select, active, version FROM modifier_groups
		WHERE ($1 OR active) AND ($2::uuid IS NULL OR id = $2)
		ORDER BY name COLLATE "vi-x-icu", id`
	selectModifiers = `SELECT group_id, id, name, price, position, active, sold_out FROM modifiers
		WHERE ($1 OR active) AND ($2::uuid IS NULL OR group_id = $2)
		ORDER BY position, name COLLATE "vi-x-icu", id`
)

// scanRows chạy query và gọi scan cho từng dòng.
func scanRows(ctx context.Context, tx pgx.Tx, query string, all bool, id *uuid.UUID, scan func(pgx.Rows) error) error {
	rows, err := tx.Query(ctx, query, all, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func readCategories(ctx context.Context, tx pgx.Tx, all bool, id *uuid.UUID) ([]Category, error) {
	result := []Category{}
	err := scanRows(ctx, tx, selectCategories, all, id, func(rows pgx.Rows) error {
		var c Category
		err := rows.Scan(&c.ID, &c.Name, &c.Position, &c.Active, &c.Version)
		result = append(result, c)
		return err
	})
	return result, err
}

func readProducts(ctx context.Context, tx pgx.Tx, all bool, id *uuid.UUID) ([]Product, error) {
	result := []Product{}
	index := map[uuid.UUID]int{}
	err := scanRows(ctx, tx, selectProducts, all, id, func(rows pgx.Rows) error {
		p := Product{Variants: []Item{}, ModifierGroupIDs: []uuid.UUID{}}
		err := rows.Scan(&p.ID, &p.CategoryID, &p.Name, &p.Description, &p.Position, &p.Active, &p.SoldOut, &p.Version, &p.ImageID)
		index[p.ID] = len(result)
		result = append(result, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	err = scanRows(ctx, tx, selectVariants, all, id, func(rows pgx.Rows) error {
		var (
			product uuid.UUID
			v       Item
		)
		err := rows.Scan(&product, &v.ID, &v.Name, &v.Price, &v.Position, &v.Active)
		if i, ok := index[product]; ok {
			result[i].Variants = append(result[i].Variants, v)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	err = scanRows(ctx, tx, selectProductGroups, all, id, func(rows pgx.Rows) error {
		var product, group uuid.UUID
		err := rows.Scan(&product, &group)
		if i, ok := index[product]; ok {
			result[i].ModifierGroupIDs = append(result[i].ModifierGroupIDs, group)
		}
		return err
	})
	return result, err
}

func readGroups(ctx context.Context, tx pgx.Tx, all bool, id *uuid.UUID) ([]ModifierGroup, error) {
	result := []ModifierGroup{}
	index := map[uuid.UUID]int{}
	err := scanRows(ctx, tx, selectGroups, all, id, func(rows pgx.Rows) error {
		g := ModifierGroup{Modifiers: []Modifier{}}
		err := rows.Scan(&g.ID, &g.Name, &g.MinSelect, &g.MaxSelect, &g.Active, &g.Version)
		index[g.ID] = len(result)
		result = append(result, g)
		return err
	})
	if err != nil {
		return nil, err
	}
	err = scanRows(ctx, tx, selectModifiers, all, id, func(rows pgx.Rows) error {
		var (
			group uuid.UUID
			m     Modifier
		)
		err := rows.Scan(&group, &m.ID, &m.Name, &m.Price, &m.Position, &m.Active, &m.SoldOut)
		if i, ok := index[group]; ok {
			result[i].Modifiers = append(result[i].Modifiers, m)
		}
		return err
	})
	return result, err
}

// readOne trả về mục có id, hoặc not_found khi không có hoặc bị ẩn.
func readOne[T any](
	ctx context.Context, tx pgx.Tx, read func(context.Context, pgx.Tx, bool, *uuid.UUID) ([]T, error),
	all bool, id uuid.UUID, what string,
) (T, error) {
	found, err := read(ctx, tx, all, &id)
	if err == nil && len(found) == 0 {
		err = notFound(what)
	}
	if err != nil {
		var zero T
		return zero, err
	}
	return found[0], nil
}

// itemTable là bảng size hoặc bảng tùy chọn. Cả hai được lưu theo cùng một quy tắc.
type itemTable struct {
	field, noun                                     string
	deferNames, checkNames, insert, update, disable string
}

var (
	variantTable  = newItemTable("product_variants", "product_id", "variants", "size")
	modifierTable = newItemTable("modifiers", "group_id", "modifiers", "tùy chọn")
)

func newItemTable(table, parent, field, noun string) itemTable {
	sql := strings.NewReplacer("{table}", table, "{parent}", parent).Replace
	return itemTable{
		field: field, noun: noun,
		deferNames: sql("SET CONSTRAINTS {table}_name_key DEFERRED"),
		checkNames: sql("SET CONSTRAINTS {table}_name_key IMMEDIATE"),
		insert:     sql("INSERT INTO {table} ({parent}, name, name_key, price, position, active) VALUES ($1, $2, $3, $4, $5, $6)"),
		update:     sql("UPDATE {table} SET name = $2, name_key = $3, price = $4, position = $5, active = $6 WHERE id = $1"),
		disable:    sql("UPDATE {table} SET active = false WHERE {parent} = $1 AND active AND id <> ALL($2)"),
	}
}

// match tìm dòng đang có cho từng mục gửi lên; uuid.Nil nghĩa là thêm dòng mới.
func (t itemTable) match(existing []Item, inputs []ItemInput) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, len(inputs))
	// Khóa tên của những dòng không được gửi kèm id. Chúng sẽ ngừng dùng, trừ khi được dùng lại.
	unsent := map[uuid.UUID]string{}
	for _, e := range existing {
		unsent[e.ID] = NameKey(e.Name)
	}
	for i, in := range inputs {
		if in.ID == nil {
			continue
		}
		field := fmt.Sprintf("%s[%d].id", t.field, i)
		if _, ok := unsent[*in.ID]; !ok {
			return nil, invalid(field, "Mục "+t.noun+" này không tồn tại hoặc bị gửi hai lần")
		}
		delete(unsent, *in.ID)
		ids[i] = *in.ID
	}
	byName := map[string]uuid.UUID{}
	for id, key := range unsent {
		byName[key] = id
	}
	seen := map[string]bool{}
	for i, in := range inputs {
		key, field := NameKey(in.Name), fmt.Sprintf("%s[%d].name", t.field, i)
		if seen[key] {
			return nil, duplicate(field, "Có hai "+t.noun+" trùng tên")
		}
		seen[key] = true
		id, ok := byName[key]
		switch {
		case !ok:
		case in.ID != nil:
			return nil, duplicate(field, "Tên này thuộc về một "+t.noun+" đang ngừng dùng")
		default:
			ids[i] = id
		}
	}
	return ids, nil
}

// save ghi inputs vào những dòng mà match đã tìm, và cho các dòng còn lại ngừng dùng.
func (t itemTable) save(ctx context.Context, tx pgx.Tx, parent uuid.UUID, ids []uuid.UUID, inputs []ItemInput) error {
	batch := &pgx.Batch{}
	// Hai dòng đổi tên cho nhau tạm thời trùng tên.
	batch.Queue(t.deferNames)
	batch.Queue(t.disable, parent, ids)
	for i, in := range inputs {
		query, id := t.update, ids[i]
		if id == uuid.Nil {
			query, id = t.insert, parent
		}
		batch.Queue(query, id, in.Name, NameKey(in.Name), in.Price, in.Position, in.Active)
	}
	batch.Queue(t.checkNames)
	return tx.SendBatch(ctx, batch).Close()
}

func countActive(items []ItemInput) int {
	n := 0
	for _, in := range items {
		if in.Active {
			n++
		}
	}
	return n
}
