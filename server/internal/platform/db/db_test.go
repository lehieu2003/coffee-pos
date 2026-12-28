package db_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

// Mã lỗi của PostgreSQL.
const (
	checkViolation  = "23514"
	uniqueViolation = "23505"
	raiseException  = "P0001"
)

func TestMigrateFromEmpty(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	url := dbtest.NewEmpty(t)

	for i := range 2 {
		if err := db.Migrate(ctx, url); err != nil {
			t.Fatalf("lần %d: %v", i+1, err)
		}
	}

	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// CI chạy test này với migration của bản sau, nên vai trò mới không được làm test lỗi.
	if n := queryInt(t, pool, "SELECT count(*) FROM roles WHERE name IN ('cashier', 'barista', 'server', 'manager')"); n != 4 {
		t.Errorf("có %d/4 vai trò", n)
	}
}

// Server và lệnh migrate dùng chung DATABASE_URL, có thể kèm tham số của pool.
func TestMigrateAcceptsPoolOptions(t *testing.T) {
	t.Parallel()
	if err := db.Migrate(t.Context(), dbtest.NewEmpty(t)+"&pool_max_conns=4"); err != nil {
		t.Error(err)
	}
}

// name_key chỉ dùng để so bằng, nên index không được phụ thuộc bản glibc.
func TestNameKeysUseCCollation(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)

	rows, err := pool.Query(t.Context(), `SELECT table_name FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name = 'name_key' AND collation_name IS DISTINCT FROM 'C'`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 0 {
		t.Errorf("name_key chưa dùng COLLATE \"C\": %v", tables)
	}
}

func TestMigrateConcurrently(t *testing.T) {
	t.Parallel()
	url := dbtest.NewEmpty(t)

	errs := make(chan error)
	for range 4 {
		go func() { errs <- db.Migrate(t.Context(), url) }()
	}
	for range 4 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func TestInvalidURLDoesNotLeakPassword(t *testing.T) {
	t.Parallel()
	const url = "postgres://app:s3cr:et@localhost:not-a-port/coffee"

	_, openErr := db.Open(t.Context(), url)
	for name, err := range map[string]error{"Open": openErr, "Migrate": db.Migrate(t.Context(), url)} {
		if err == nil {
			t.Errorf("%s: cần lỗi", name)
		} else if strings.Contains(err.Error(), "s3cr") {
			t.Errorf("%s: lỗi có chứa mật khẩu", name)
		}
	}
}

func TestTimesAreUTC(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)

	var got time.Time
	if err := pool.QueryRow(t.Context(), "SELECT timestamptz '2026-01-02 03:04:05+07'").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 1, 1, 20, 4, 5, 0, time.UTC); got != want {
		t.Errorf("got %v, cần %v", got, want)
	}
}

func TestInTxRollsBack(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	boom := errors.New("boom")

	err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "INSERT INTO categories (name, name_key) VALUES ('Trà', 'trà')"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, cần %v", err, boom)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM categories"); n != 0 {
		t.Errorf("còn %d dòng sau khi rollback", n)
	}
}

func TestInTxCommits(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)

	err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "INSERT INTO categories (name, name_key) VALUES ('Trà', 'trà')")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM categories"); n != 1 {
		t.Errorf("có %d dòng, cần 1", n)
	}
}

func TestAuditIsAppendOnly(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	mustExec(t, pool, `INSERT INTO audit_logs (action, entity_type, entity_id, after)
		VALUES ('product.create', 'product', uuidv7(), '{"price": 35000}')`)

	for _, sql := range []string{
		"UPDATE audit_logs SET reason = 'x'",
		"DELETE FROM audit_logs",
		"TRUNCATE audit_logs",
	} {
		_, err := pool.Exec(t.Context(), sql)
		wantPgError(t, sql, err, raiseException, "")
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM audit_logs WHERE reason IS NULL"); n != 1 {
		t.Errorf("còn %d dòng nguyên vẹn, cần 1", n)
	}
}

// Transaction bắt đầu trước nhưng phải chờ khóa sẽ ghi nhật ký sau. Giờ của nhật ký phải theo lúc ghi.
func TestAuditTimeIsWriteTime(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	insert := "INSERT INTO audit_logs (action, entity_type, entity_id) VALUES ($1, 'staff', uuidv7())"
	err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "SELECT now()"); err != nil {
			return err
		}
		mustExec(t, pool, insert, "ghi trước")
		_, err := tx.Exec(t.Context(), insert, "ghi sau")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, pool, `SELECT count(*) FROM audit_logs a JOIN audit_logs b ON a.created_at < b.created_at
		WHERE a.action = 'ghi trước' AND b.action = 'ghi sau'`); n != 1 {
		t.Error("nhật ký sai thứ tự")
	}
}

func TestNegativePriceRejected(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	m := newMenu(t, pool)

	_, err := pool.Exec(t.Context(), "UPDATE product_variants SET price = -1 WHERE id = $1", m.variantM)
	wantPgError(t, "size", err, checkViolation, "product_variants_price_check")
	_, err = pool.Exec(t.Context(), "UPDATE modifiers SET price = -1 WHERE id = $1", m.modifier)
	wantPgError(t, "tùy chọn", err, checkViolation, "modifiers_price_check")
}

// Giới hạn lấy từ hợp đồng API, nên đổi một bên mà quên bên kia thì test lỗi.
func TestLimitsMatchContract(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	newMenu(t, pool)
	mustExec(t, pool, "INSERT INTO users (username, display_name, password_hash) VALUES ('lan', 'Lan', 'x')")

	spec, err := httpapi.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	schema := func(name string, property ...string) *openapi3.Schema {
		s := spec.Components.Schemas[name].Value
		for _, p := range property {
			s = s.Properties[p].Value
		}
		return s
	}

	for _, c := range []struct {
		column string
		limits *openapi3.Schema
	}{
		{"categories.position", schema("Position")},
		{"products.position", schema("Position")},
		{"product_variants.position", schema("Position")},
		{"product_variants.price", schema("Price")},
		{"modifiers.position", schema("Position")},
		{"modifiers.price", schema("Price")},
		{"modifier_groups.max_select", schema("SelectCount")},
		{"modifier_groups.min_select", schema("SelectCount")},
		{"categories.version", schema("CategoryUpdate", "version")},
		{"products.version", schema("ProductUpdate", "version")},
		{"modifier_groups.version", schema("ModifierGroupUpdate", "version")},
	} {
		lo := int64(*c.limits.Min)
		wantColumn(t, pool, c.column, lo, true)
		wantColumn(t, pool, c.column, lo-1, false)
		// Giá trị tối đa của version là của chính kiểu bigint.
		if !strings.HasSuffix(c.column, ".version") {
			hi := int64(*c.limits.Max)
			wantColumn(t, pool, c.column, hi, true)
			wantColumn(t, pool, c.column, hi+1, false)
		}
	}

	for _, c := range []struct {
		column string
		limits *openapi3.Schema
	}{
		{"users.username", schema("Username")},
		{"users.display_name", schema("Name")},
		{"categories.name", schema("Name")},
		{"products.name", schema("Name")},
		{"products.description", schema("ProductUpdate", "description")},
		{"product_variants.name", schema("Name")},
		{"modifier_groups.name", schema("Name")},
		{"modifiers.name", schema("Name")},
	} {
		// Độ dài tính theo ký tự, không theo byte.
		char := "ớ"
		if c.limits.Pattern != "" {
			char = "a"
		}
		lo, hi := int(c.limits.MinLength), int(*c.limits.MaxLength) //nolint:gosec // Giới hạn nhỏ trong hợp đồng.
		wantColumn(t, pool, c.column, strings.Repeat(char, lo), true)
		if lo > 0 {
			wantColumn(t, pool, c.column, strings.Repeat(char, lo-1), false)
		}
		wantColumn(t, pool, c.column, strings.Repeat(char, hi), true)
		wantColumn(t, pool, c.column, strings.Repeat(char, hi+1), false)
	}

	for _, name := range []string{"lê", "a b", "a@b", "ab\n"} {
		wantColumn(t, pool, "users.username", name, false)
	}
	wantColumn(t, pool, "users.username", "Az09._-", true)
	wantColumn(t, pool, "categories.name", " Trà", false)
	wantColumn(t, pool, "categories.name", " ", false)

	var roles []string
	for _, role := range schema("Role").Enum {
		roles = append(roles, role.(string))
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM roles WHERE name = ANY($1)", roles); n != len(roles) {
		t.Errorf("bảng roles có %d/%d vai trò của hợp đồng", n, len(roles))
	}
}

func TestMinSelectNotAboveMaxSelect(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)

	insert := "INSERT INTO modifier_groups (name, name_key, min_select, max_select) VALUES ('Đá', 'đá', $1, $2)"
	_, err := pool.Exec(t.Context(), insert, 2, 1)
	wantPgError(t, "min > max", err, checkViolation, "modifier_groups_select_check")
	mustExec(t, pool, insert, 1, 1)
}

func TestVersionStartsAtOne(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	newMenu(t, pool)

	for _, table := range []string{"categories", "products", "modifier_groups"} {
		if v := queryInt(t, pool, "SELECT version FROM "+table); v != 1 {
			t.Errorf("%s.version = %d, cần 1", table, v)
		}
	}
}

func TestUsernameUniqueIgnoringCase(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)

	insert := "INSERT INTO users (username, display_name, password_hash) VALUES ($1, 'Lan', 'x')"
	mustExec(t, pool, insert, "lan")
	_, err := pool.Exec(t.Context(), insert, "LAN")
	wantPgError(t, "LAN", err, uniqueViolation, "users_username_key")
}

func TestDuplicateNamesRejected(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	m := newMenu(t, pool)
	mustExec(t, pool, "INSERT INTO categories (name, name_key) VALUES ('Trà', 'trà')")
	mustExec(t, pool, `INSERT INTO products (category_id, name, name_key)
		SELECT id, 'Latte', 'latte' FROM categories WHERE name_key = 'trà'`)

	for _, c := range []struct {
		constraint, sql string
		args            []any
	}{
		{"categories_name_key", "INSERT INTO categories (name, name_key) VALUES ('TRÀ', 'trà')", nil},
		{"products_name_key", "INSERT INTO products (category_id, name, name_key) VALUES ($1, 'LATTE', 'latte')", []any{m.category}},
		{"product_variants_name_key", "INSERT INTO product_variants (product_id, name, name_key, price) VALUES ($1, 'm', 'm', 0)", []any{m.product}},
		{"modifier_groups_name_key", "INSERT INTO modifier_groups (name, name_key, min_select, max_select) VALUES ('TOPPING', 'topping', 0, 1)", nil},
		{"modifiers_name_key", "INSERT INTO modifiers (group_id, name, name_key, price) VALUES ($1, 'thạch', 'thạch', 0)", []any{m.group}},
	} {
		_, err := pool.Exec(t.Context(), c.sql, c.args...)
		wantPgError(t, c.constraint, err, uniqueViolation, c.constraint)
	}
}

// PUT menu cập nhật từng dòng, nên giữa chừng hai size hoặc hai tùy chọn có thể trùng tên.
func TestSwapChildNames(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	m := newMenu(t, pool)
	mustExec(t, pool, "INSERT INTO modifiers (group_id, name, name_key, price) VALUES ($1, 'Kem', 'kem', 0)", m.group)

	for _, c := range []struct{ table, constraint, a, b string }{
		{"product_variants", "product_variants_name_key", "m", "l"},
		{"modifiers", "modifiers_name_key", "thạch", "kem"},
	} {
		var idA, idB string
		selectID := "SELECT id FROM " + c.table + " WHERE name_key = $1"
		if err := pool.QueryRow(t.Context(), selectID, c.a).Scan(&idA); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(t.Context(), selectID, c.b).Scan(&idB); err != nil {
			t.Fatal(err)
		}
		rename := func(tx pgx.Tx, id, name string) error {
			_, err := tx.Exec(t.Context(), "UPDATE "+c.table+" SET name = $2, name_key = $2 WHERE id = $1", id, name)
			return err
		}

		err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), "SET CONSTRAINTS "+c.constraint+" DEFERRED")
			return errors.Join(err, rename(tx, idA, c.b), rename(tx, idB, c.a))
		})
		if err != nil {
			t.Fatalf("%s: hoán đổi: %v", c.table, err)
		}
		if n := queryInt(t, pool, "SELECT count(*) FROM "+c.table+" WHERE (id, name_key) IN (($1, $2), ($3, $4))", idA, c.b, idB, c.a); n != 2 {
			t.Errorf("%s: tên chưa được hoán đổi", c.table)
		}

		// SET CONSTRAINTS ... IMMEDIATE báo trùng ngay trong transaction, không đợi đến lúc commit.
		err = db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), "SET CONSTRAINTS "+c.constraint+" DEFERRED"); err != nil {
				return err
			}
			if err := rename(tx, idA, c.a); err != nil {
				return err
			}
			_, err := tx.Exec(t.Context(), "SET CONSTRAINTS "+c.constraint+" IMMEDIATE")
			wantPgError(t, c.table+": trùng tên", err, uniqueViolation, c.constraint)
			return err
		})
		if err == nil {
			t.Errorf("%s: lưu được hai dòng trùng tên", c.table)
		}
	}
}

func TestReorderProductGroups(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	m := newMenu(t, pool)
	mustExec(t, pool, "INSERT INTO modifier_groups (name, name_key, min_select, max_select) VALUES ('Đá', 'đá', 1, 1)")
	mustExec(t, pool, `INSERT INTO product_modifier_groups (product_id, modifier_group_id, position)
		SELECT $1, id, row_number() OVER (ORDER BY name_key) - 1 FROM modifier_groups`, m.product)

	mustExec(t, pool, "UPDATE product_modifier_groups SET position = 1 - position WHERE product_id = $1", m.product)
	_, err := pool.Exec(t.Context(), "UPDATE product_modifier_groups SET position = 0 WHERE product_id = $1", m.product)
	wantPgError(t, "trùng vị trí", err, uniqueViolation, "product_modifier_groups_position_key")

	// Vị trí từ 0 đến 19 và không trùng, nên một món có tối đa 20 nhóm như hợp đồng.
	spec, err := httpapi.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	limit := int(*spec.Components.Schemas["ProductUpdate"].Value.Properties["modifier_group_ids"].Value.MaxItems) //nolint:gosec // Giới hạn nhỏ trong hợp đồng.
	setLast := "UPDATE product_modifier_groups SET position = $2 WHERE product_id = $1 AND position = (SELECT max(position) FROM product_modifier_groups)"
	mustExec(t, pool, setLast, m.product, limit-1)
	_, err = pool.Exec(t.Context(), setLast, m.product, limit)
	wantPgError(t, "quá số nhóm", err, checkViolation, "product_modifier_groups_position_check")
}

type menu struct {
	category, product, variantM, group, modifier string
}

// newMenu tạo món Latte có size M, L và nhóm Topping có Thạch.
func newMenu(t *testing.T, pool *pgxpool.Pool) menu {
	t.Helper()
	insert := func(sql string, args ...any) (id string) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), sql+" RETURNING id", args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	var m menu
	m.category = insert("INSERT INTO categories (name, name_key) VALUES ('Cà phê', 'cà phê')")
	m.product = insert("INSERT INTO products (category_id, name, name_key) VALUES ($1, 'Latte', 'latte')", m.category)
	m.variantM = insert("INSERT INTO product_variants (product_id, name, name_key, price) VALUES ($1, 'M', 'm', 35000)", m.product)
	insert("INSERT INTO product_variants (product_id, name, name_key, price) VALUES ($1, 'L', 'l', 45000)", m.product)
	m.group = insert("INSERT INTO modifier_groups (name, name_key, min_select, max_select) VALUES ('Topping', 'topping', 0, 3)")
	m.modifier = insert("INSERT INTO modifiers (group_id, name, name_key, price) VALUES ($1, 'Thạch', 'thạch', 5000)", m.group)
	return m
}

// wantColumn thử ghi value vào cột "bảng.cột" của một dòng rồi bỏ thay đổi.
func wantColumn(t *testing.T, pool *pgxpool.Pool, column string, value any, ok bool) {
	t.Helper()
	table, name, _ := strings.Cut(column, ".")
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()

	set := name + " = $1"
	if name == "min_select" {
		// Không để ràng buộc min <= max che mất giới hạn của min.
		set += ", max_select = 50"
	}
	if name == "max_select" {
		set += ", min_select = 0"
	}
	tag, err := tx.Exec(t.Context(), fmt.Sprintf("UPDATE %s SET %s WHERE id = (SELECT id FROM %s LIMIT 1)", table, set, table), value)
	label := fmt.Sprintf("%s = %.20v", column, value)
	switch {
	case !ok:
		wantPgError(t, label, err, checkViolation, "")
	case err != nil:
		t.Errorf("%s: %v", label, err)
	case tag.RowsAffected() != 1:
		t.Errorf("%s: không có dòng nào để thử", label)
	}
}

func wantPgError(t *testing.T, label string, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || (constraint != "" && pgErr.ConstraintName != constraint) {
		t.Errorf("%s: err = %v, cần mã %s %s", label, err, code, constraint)
	}
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func queryInt(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) (n int) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}
