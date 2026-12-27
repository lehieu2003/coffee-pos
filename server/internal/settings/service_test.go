package settings_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/settings"
)

// asManager trả về ctx của một quản lý có trong database, vì nhật ký trỏ đến người thực hiện.
func asManager(t *testing.T, pool *pgxpool.Pool) (context.Context, uuid.UUID) {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(t.Context(),
		"INSERT INTO users (username, display_name, password_hash) VALUES ('quanly', 'Quản lý', 'x') RETURNING id").Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return auth.WithSession(t.Context(), auth.Session{Principal: auth.Principal{StaffID: id, Roles: []string{"manager"}}}), id
}

var input = settings.Input{
	ShopName: "Quán Mây", Address: "1 Đường A", Phone: "028 1234 5678", ReceiptFooter: "Cảm ơn\nHẹn gặp lại",
	PublicURL: "https://hoadon.example.com",
}

func TestUpdateIsAudited(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx, manager := asManager(t, pool)
	s := settings.NewService(pool)

	before, err := s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if before.ShopName != "Coffee POS" || before.Version != 1 {
		t.Errorf("thông tin lúc mới cài = %+v", before)
	}
	updated, err := s.Update(ctx, 1, input)
	if err != nil {
		t.Fatal(err)
	}
	want := settings.Settings{
		ID: before.ID, ShopName: input.ShopName, Address: input.Address, Phone: input.Phone,
		ReceiptFooter: input.ReceiptFooter, PublicURL: input.PublicURL, Version: 2,
	}
	if updated != want {
		t.Errorf("sau khi sửa = %+v, cần %+v", updated, want)
	}
	if read, err := s.Get(ctx); err != nil || read != want {
		t.Errorf("đọc lại = %+v, %v", read, err)
	}

	var n int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE actor_id = $1 AND action = 'settings.update'
		AND entity_type = 'settings' AND entity_id = $2
		AND before->>'shop_name' = 'Coffee POS' AND (before->>'version')::int = 1
		AND after->>'shop_name' = 'Quán Mây' AND after->>'public_url' = $3 AND (after->>'version')::int = 2`,
		manager, before.ID, input.PublicURL).Scan(&n)
	if err != nil || n != 1 {
		t.Errorf("có %d dòng nhật ký đúng, %v", n, err)
	}
}

func TestStaleVersionChangesNothing(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx, _ := asManager(t, pool)
	s := settings.NewService(pool)
	if _, err := s.Update(ctx, 1, input); err != nil {
		t.Fatal(err)
	}

	stale := input
	stale.ShopName = "Tên cũ"
	_, err := s.Update(ctx, 1, stale)
	var apiErr apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusConflict || apiErr.Code != apierr.CodeVersionConflict {
		t.Errorf("lỗi = %v, cần version_conflict", err)
	}
	if got, err := s.Get(ctx); err != nil || got.ShopName != input.ShopName || got.Version != 2 {
		t.Errorf("thông tin quán = %+v, %v", got, err)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM audit_logs").Scan(&n); err != nil || n != 1 {
		t.Errorf("nhật ký có %d dòng, cần 1: %v", n, err)
	}
}

func TestConcurrentUpdatesOneWins(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx, _ := asManager(t, pool)
	s := settings.NewService(pool)

	errs := make([]error, 10)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = s.Update(ctx, 1, input) })
	}
	wg.Wait()
	saved := 0
	for _, err := range errs {
		var apiErr apierr.Error
		switch {
		case err == nil:
			saved++
		case !errors.As(err, &apiErr) || apiErr.Code != apierr.CodeVersionConflict:
			t.Errorf("lỗi = %v, cần version_conflict", err)
		}
	}
	if saved != 1 {
		t.Errorf("%d lần sửa cùng thành công, cần 1", saved)
	}
}
