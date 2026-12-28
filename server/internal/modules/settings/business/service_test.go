package business_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	settingsbiz "github.com/lehieu2003/coffee-pos/server/internal/modules/settings/business"
	settingsmodel "github.com/lehieu2003/coffee-pos/server/internal/modules/settings/model"
	settingsrepo "github.com/lehieu2003/coffee-pos/server/internal/modules/settings/repository"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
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

var input = settingsmodel.Input{
	ShopName: "Quán Mây", Address: "1 Đường A", Phone: "028 1234 5678", ReceiptFooter: "Cảm ơn\nHẹn gặp lại",
	PublicURL: "https://hoadon.example.com",
}

func TestUpdateIsAudited(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx, manager := asManager(t, pool)
	s := settingsbiz.NewService(settingsrepo.New(pool))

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
	want := settingsmodel.Settings{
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
	s := settingsbiz.NewService(settingsrepo.New(pool))
	if _, err := s.Update(ctx, 1, input); err != nil {
		t.Fatal(err)
	}

	stale := input
	stale.ShopName = "Tên cũ"
	_, err := s.Update(ctx, 1, stale)
	var apiErr apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != apierr.CodeVersionConflict {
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
	s := settingsbiz.NewService(settingsrepo.New(pool))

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

// Khách mở địa chỉ này từ Internet, nên nó phải là tên miền.
func TestPublicURLNeedsDomain(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx, _ := asManager(t, pool)
	s := settingsbiz.NewService(settingsrepo.New(pool))
	label := strings.Repeat("a", 63)
	for _, url := range []string{
		"https://.", "https://-", "https://a..b", "https://.a.vn", "https://a.vn.", "https://-a.vn", "https://a-.vn",
		"https://a.vn:0", "https://a.vn:00", "https://a.vn:65536", "https://a.vn:99999",
		"https://localhost", "https://LOCALHOST", "https://localhost:8080", "https://quan.localhost", "https://quan",
		"https://192.0.2.1", "https://192.0.2.1:443", "https://127.1", "https://1", "https://0x7f.0x1", "https://a.1",
		"https://" + label + "a.vn",
		"https://a.vn/", "http://a.vn", "https://[2001:db8::1]", "https://a@b.vn", "a.vn",
	} {
		in := input
		in.PublicURL = url
		_, err := s.Update(ctx, 1, in)
		var apiErr apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != apierr.CodeInvalidRequest ||
			apiErr.Field != "public_url" || apiErr.Message == "" {
			t.Errorf("%s: lỗi = %v, cần invalid_request ở public_url", url, err)
		}
	}
	version := int64(1)
	for _, url := range []string{
		"", "https://a.vn", "https://hoadon.example.com:8443", "https://a.vn:65535", "https://1.a.vn", "https://xn--qun-qla.vn",
		"https://" + label + ".xn--p1ai", "https://a--b.vn",
	} {
		in := input
		in.PublicURL = url
		if _, err := s.Update(ctx, version, in); err != nil {
			t.Errorf("%s: %v", url, err)
			continue
		}
		version++
	}
}
