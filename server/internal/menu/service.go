// Package menu quản lý danh mục, món, size và nhóm tùy chọn.
package menu

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/events"
)

// Category là một danh mục. Thẻ json của các kiểu trong package này dùng cho nhật ký.
type Category struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Position int32     `json:"position"`
	Active   bool      `json:"active"`
	Version  int64     `json:"version"`
}

// Item là một dòng có tên và giá: size của món, hoặc phần chung của tùy chọn.
type Item struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Price    int64     `json:"price"`
	Position int32     `json:"position"`
	Active   bool      `json:"active"`
}

// Product là một món cùng các size. Danh sách không bao giờ là nil.
type Product struct {
	ID               uuid.UUID   `json:"id"`
	CategoryID       uuid.UUID   `json:"category_id"`
	Name             string      `json:"name"`
	Description      string      `json:"description"`
	Position         int32       `json:"position"`
	Active           bool        `json:"active"`
	SoldOut          bool        `json:"sold_out"`
	Version          int64       `json:"version"`
	Variants         []Item      `json:"variants"`
	ModifierGroupIDs []uuid.UUID `json:"modifier_group_ids"`
	// ImageID là mã ảnh, nil khi món chưa có ảnh. Mã đổi mỗi khi ảnh đổi.
	ImageID *uuid.UUID `json:"image_id,omitempty"`
}

// Modifier là một tùy chọn trong nhóm.
type Modifier struct {
	Item
	SoldOut bool `json:"sold_out"`
}

// ModifierGroup là một nhóm tùy chọn. Modifiers không bao giờ là nil.
type ModifierGroup struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	MinSelect int32      `json:"min_select"`
	MaxSelect int32      `json:"max_select"`
	Active    bool       `json:"active"`
	Version   int64      `json:"version"`
	Modifiers []Modifier `json:"modifiers"`
}

// Menu là toàn bộ menu. Danh sách không bao giờ là nil.
type Menu struct {
	Categories     []Category
	Products       []Product
	ModifierGroups []ModifierGroup
}

// CategoryInput là nội dung danh mục khi thêm hoặc sửa. Các kiểu Input đã được kiểm tra theo hợp đồng
// về độ dài, khoảng giá trị và khoảng trắng hai đầu.
type CategoryInput struct {
	Name     string
	Position int32
	Active   bool
}

// ItemInput là một size hoặc tùy chọn gửi lên. ID là nil khi thêm mới.
type ItemInput struct {
	ID       *uuid.UUID
	Name     string
	Price    int64
	Position int32
	Active   bool
}

// ProductInput là nội dung món khi thêm hoặc sửa.
type ProductInput struct {
	CategoryID       uuid.UUID
	Name             string
	Description      string
	Position         int32
	Active           bool
	Variants         []ItemInput
	ModifierGroupIDs []uuid.UUID
}

// ModifierGroupInput là nội dung nhóm tùy chọn khi thêm hoặc sửa.
type ModifierGroupInput struct {
	Name      string
	MinSelect int32
	MaxSelect int32
	Active    bool
	Modifiers []ItemInput
}

// Service đọc và sửa menu. Quyền của từng operation do httpapi kiểm tra; Service chỉ tự xem người gọi có
// menu.manage không để quyết định có cho thấy mục ngừng dùng.
type Service struct {
	pool *pgxpool.Pool
	// converting giữ lượt đổi ảnh: mỗi lúc chỉ một, vì giải mã ảnh lớn tốn nhiều bộ nhớ.
	converting chan struct{}
}

// NewService tạo Service dùng pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, converting: make(chan struct{}, 1)}
}

func canManage(ctx context.Context) bool {
	p, ok := auth.PrincipalFrom(ctx)
	return ok && p.Can(auth.MenuManage)
}

// Menu trả về toàn bộ menu tại một thời điểm, bằng số truy vấn cố định. includeInactive bị bỏ qua khi người gọi
// không có menu.manage.
func (s *Service) Menu(ctx context.Context, includeInactive bool) (Menu, error) {
	all := includeInactive && canManage(ctx)
	var menu Menu
	// Mọi truy vấn phải thấy cùng một bản dữ liệu, nếu không món có thể nhắc đến nhóm không có trong phản hồi.
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) (err error) {
		if menu.Categories, err = readCategories(ctx, tx, all, nil); err != nil {
			return err
		}
		if menu.Products, err = readProducts(ctx, tx, all, nil); err != nil {
			return err
		}
		menu.ModifierGroups, err = readGroups(ctx, tx, all, nil)
		return err
	})
	return menu, err
}

// record ghi nhật ký của một thay đổi và báo cho các máy bán. Mọi việc ghi menu phải kết thúc bằng hàm này.
func record(ctx context.Context, tx pgx.Tx, entry audit.Entry) error {
	if err := audit.Record(ctx, tx, entry); err != nil {
		return err
	}
	return events.Notify(ctx, tx, events.Menu)
}

const categoryNameQuery = "SELECT active FROM categories WHERE name_key = $1"

// CreateCategory thêm danh mục.
func (s *Service) CreateCategory(ctx context.Context, in CategoryInput) (Category, error) {
	var c Category
	err := s.write(ctx, func(tx pgx.Tx) error {
		c = Category{Name: in.Name, Position: in.Position, Active: in.Active, Version: 1}
		err := tx.QueryRow(ctx, "INSERT INTO categories (name, name_key, position, active) VALUES ($1, $2, $3, $4) RETURNING id",
			in.Name, NameKey(in.Name), in.Position, in.Active).Scan(&c.ID)
		if err != nil {
			return err
		}
		return record(ctx, tx, audit.Entry{Action: "category.create", EntityType: "category", EntityID: c.ID, After: c})
	})
	return c, s.explain(ctx, err, "Danh mục", categoryNameQuery, NameKey(in.Name))
}

// UpdateCategory thay nội dung danh mục nếu version vẫn là bản mới nhất.
func (s *Service) UpdateCategory(ctx context.Context, id uuid.UUID, version int64, in CategoryInput) (Category, error) {
	var c Category
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, lockCategory, "danh mục", id); err != nil {
			return err
		}
		before, err := readOne(ctx, tx, readCategories, true, id, "danh mục")
		if err != nil {
			return err
		}
		if before.Version != version {
			return versionConflict("Danh mục")
		}
		c = Category{ID: id, Name: in.Name, Position: in.Position, Active: in.Active, Version: version + 1}
		_, err = tx.Exec(ctx, "UPDATE categories SET name = $2, name_key = $3, position = $4, active = $5, version = $6 WHERE id = $1",
			id, c.Name, NameKey(c.Name), c.Position, c.Active, c.Version)
		if err != nil {
			return err
		}
		return record(ctx, tx, audit.Entry{
			Action: "category.update", EntityType: "category", EntityID: id, Before: before, After: c,
		})
	})
	return c, s.explain(ctx, err, "Danh mục", categoryNameQuery, NameKey(in.Name))
}

const productNameQuery = "SELECT active FROM products WHERE category_id = $1 AND name_key = $2"

// check kiểm tra những gì chỉ cần nội dung gửi lên.
func (in ProductInput) check() error {
	if countActive(in.Variants) == 0 {
		return invalid("variants", "Món cần ít nhất một size đang bán")
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range in.ModifierGroupIDs {
		if seen[id] {
			return invalid("modifier_group_ids", "Có nhóm tùy chọn bị trùng")
		}
		seen[id] = true
	}
	return nil
}

// CreateProduct thêm món cùng size và nhóm tùy chọn.
func (s *Service) CreateProduct(ctx context.Context, in ProductInput) (Product, error) {
	var p Product
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := in.check(); err != nil {
			return err
		}
		ids, err := variantTable.match(nil, in.Variants)
		if err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO products (category_id, name, name_key, description, position, active)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			in.CategoryID, in.Name, NameKey(in.Name), in.Description, in.Position, in.Active).Scan(&id)
		if err != nil {
			return err
		}
		p, err = saveProductParts(ctx, tx, id, ids, in)
		if err != nil {
			return err
		}
		return record(ctx, tx, audit.Entry{Action: "product.create", EntityType: "product", EntityID: id, After: p})
	})
	return p, s.explain(ctx, err, "Món", productNameQuery, in.CategoryID, NameKey(in.Name))
}

// UpdateProduct thay toàn bộ nội dung món, trừ sold_out, nếu version vẫn là bản mới nhất.
func (s *Service) UpdateProduct(ctx context.Context, id uuid.UUID, version int64, in ProductInput) (Product, error) {
	var p Product
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, lockProduct, "món", id); err != nil {
			return err
		}
		before, err := readOne(ctx, tx, readProducts, true, id, "món")
		if err != nil {
			return err
		}
		if before.Version != version {
			return versionConflict("Món")
		}
		if err := in.check(); err != nil {
			return err
		}
		ids, err := variantTable.match(before.Variants, in.Variants)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE products SET category_id = $2, name = $3, name_key = $4, description = $5,
			position = $6, active = $7, version = version + 1 WHERE id = $1`,
			id, in.CategoryID, in.Name, NameKey(in.Name), in.Description, in.Position, in.Active)
		if err != nil {
			return err
		}
		p, err = saveProductParts(ctx, tx, id, ids, in)
		if err != nil {
			return err
		}
		return record(ctx, tx, audit.Entry{
			Action: "product.update", EntityType: "product", EntityID: id, Before: before, After: p,
		})
	})
	return p, s.explain(ctx, err, "Món", productNameQuery, in.CategoryID, NameKey(in.Name))
}

// saveProductParts lưu size và nhóm của món rồi đọc lại cả món.
func saveProductParts(ctx context.Context, tx pgx.Tx, id uuid.UUID, variants []uuid.UUID, in ProductInput) (Product, error) {
	if err := variantTable.save(ctx, tx, id, variants, in.Variants); err != nil {
		return Product{}, err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM product_modifier_groups WHERE product_id = $1", id); err != nil {
		return Product{}, err
	}
	_, err := tx.Exec(ctx, `INSERT INTO product_modifier_groups (product_id, modifier_group_id, position)
		SELECT $1, group_id, n - 1 FROM unnest($2::uuid[]) WITH ORDINALITY AS g (group_id, n)`, id, in.ModifierGroupIDs)
	if err != nil {
		return Product{}, err
	}
	return readOne(ctx, tx, readProducts, true, id, "món")
}

// SetProductAvailability đánh dấu món hết hàng hoặc còn hàng, không đổi version. Người không có menu.manage chỉ
// đổi được và chỉ thấy những gì có trong menu mặc định.
func (s *Service) SetProductAvailability(ctx context.Context, id uuid.UUID, soldOut bool) (Product, error) {
	var p Product
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, lockProduct, "món", id); err != nil {
			return err
		}
		var err error
		if p, err = readOne(ctx, tx, readProducts, canManage(ctx), id, "món"); err != nil || p.SoldOut == soldOut {
			return err
		}
		p.SoldOut = soldOut
		return setSoldOut(ctx, tx, "UPDATE products SET sold_out = $2 WHERE id = $1", "product", id, soldOut)
	})
	return p, err
}

// setSoldOut đổi sold_out và ghi nhật ký. Chỉ gọi khi giá trị thật sự thay đổi.
func setSoldOut(ctx context.Context, tx pgx.Tx, query, entity string, id uuid.UUID, soldOut bool) error {
	if _, err := tx.Exec(ctx, query, id, soldOut); err != nil {
		return err
	}
	return record(ctx, tx, audit.Entry{
		Action: entity + ".availability", EntityType: entity, EntityID: id,
		Before: map[string]bool{"sold_out": !soldOut}, After: map[string]bool{"sold_out": soldOut},
	})
}

const groupNameQuery = "SELECT active FROM modifier_groups WHERE name_key = $1"

// check kiểm tra số tùy chọn phải chọn. Tùy chọn không được gửi sẽ ngừng dùng, nên chỉ cần đếm những gì gửi lên.
func (in ModifierGroupInput) check() error {
	if in.MinSelect > in.MaxSelect {
		return invalid("min_select", "Số tùy chọn tối thiểu lớn hơn số tối đa")
	}
	if in.Active && countActive(in.Modifiers) < int(in.MinSelect) {
		return invalid("min_select", "Nhóm có ít tùy chọn đang dùng hơn số tối thiểu phải chọn")
	}
	return nil
}

// CreateModifierGroup thêm nhóm cùng các tùy chọn.
func (s *Service) CreateModifierGroup(ctx context.Context, in ModifierGroupInput) (ModifierGroup, error) {
	var g ModifierGroup
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := in.check(); err != nil {
			return err
		}
		ids, err := modifierTable.match(nil, in.Modifiers)
		if err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO modifier_groups (name, name_key, min_select, max_select, active)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			in.Name, NameKey(in.Name), in.MinSelect, in.MaxSelect, in.Active).Scan(&id)
		if err != nil {
			return err
		}
		if err := modifierTable.save(ctx, tx, id, ids, in.Modifiers); err != nil {
			return err
		}
		if g, err = readOne(ctx, tx, readGroups, true, id, "nhóm tùy chọn"); err != nil {
			return err
		}
		return record(ctx, tx, audit.Entry{
			Action: "modifier_group.create", EntityType: "modifier_group", EntityID: id, After: g,
		})
	})
	return g, s.explain(ctx, err, "Nhóm tùy chọn", groupNameQuery, NameKey(in.Name))
}

// UpdateModifierGroup thay toàn bộ nội dung nhóm, trừ sold_out của tùy chọn, nếu version vẫn là bản mới nhất.
func (s *Service) UpdateModifierGroup(
	ctx context.Context, id uuid.UUID, version int64, in ModifierGroupInput,
) (ModifierGroup, error) {
	var g ModifierGroup
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, lockGroup, "nhóm tùy chọn", id); err != nil {
			return err
		}
		before, err := readOne(ctx, tx, readGroups, true, id, "nhóm tùy chọn")
		if err != nil {
			return err
		}
		if before.Version != version {
			return versionConflict("Nhóm tùy chọn")
		}
		if err := in.check(); err != nil {
			return err
		}
		existing := make([]Item, len(before.Modifiers))
		for i, m := range before.Modifiers {
			existing[i] = m.Item
		}
		ids, err := modifierTable.match(existing, in.Modifiers)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE modifier_groups SET name = $2, name_key = $3, min_select = $4, max_select = $5,
			active = $6, version = version + 1 WHERE id = $1`,
			id, in.Name, NameKey(in.Name), in.MinSelect, in.MaxSelect, in.Active)
		if err != nil {
			return err
		}
		if err := modifierTable.save(ctx, tx, id, ids, in.Modifiers); err != nil {
			return err
		}
		if g, err = readOne(ctx, tx, readGroups, true, id, "nhóm tùy chọn"); err != nil {
			return err
		}
		return record(ctx, tx, audit.Entry{
			Action: "modifier_group.update", EntityType: "modifier_group", EntityID: id, Before: before, After: g,
		})
	})
	return g, s.explain(ctx, err, "Nhóm tùy chọn", groupNameQuery, NameKey(in.Name))
}

// SetModifierAvailability đánh dấu tùy chọn hết hàng hoặc còn hàng, không đổi version của nhóm. Người không có
// menu.manage chỉ đổi được tùy chọn có trong menu mặc định.
func (s *Service) SetModifierAvailability(ctx context.Context, id uuid.UUID, soldOut bool) (Modifier, error) {
	var m Modifier
	err := s.write(ctx, func(tx pgx.Tx) error {
		// Khóa nhóm chứ không chỉ khóa tùy chọn, để thấy đúng trạng thái của nhóm đang được sửa.
		if err := lock(ctx, tx, lockModifierGroup, "tùy chọn", id); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT m.id, m.name, m.price, m.position, m.active, m.sold_out
			FROM modifiers m JOIN modifier_groups g ON g.id = m.group_id
			WHERE m.id = $1 AND ($2 OR (m.active AND g.active))`, id, canManage(ctx)).
			Scan(&m.ID, &m.Name, &m.Price, &m.Position, &m.Active, &m.SoldOut)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("tùy chọn")
		}
		if err != nil || m.SoldOut == soldOut {
			return err
		}
		m.SoldOut = soldOut
		return setSoldOut(ctx, tx, "UPDATE modifiers SET sold_out = $2 WHERE id = $1", "modifier", id, soldOut)
	})
	return m, err
}
