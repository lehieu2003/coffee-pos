package menu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (f fixture) coffee(t *testing.T) Product {
	t.Helper()
	return f.product(t, productInput(f.category(t, "Cà phê").ID, "Bạc xỉu", item("M", 35000, 0)))
}

func (f fixture) withImage(t *testing.T, p Product) Product {
	t.Helper()
	return must[Product](t)(f.SetProductImage(f.manager, p.ID, p.Version, encodeJPEG(t, upright(40, 30))))
}

func (f fixture) images(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM product_images").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestProductImageLifecycle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	plain := f.coffee(t)
	if plain.ImageID != nil {
		t.Fatalf("món mới có ảnh %v", plain.ImageID)
	}

	first := f.withImage(t, plain)
	want := plain
	want.Version, want.ImageID = 2, first.ImageID
	equal(t, "món sau khi thêm ảnh", first, want)
	equal(t, "món trong menu", f.find(t, plain.ID), want)
	content := must[[]byte](t)(f.ProductImage(f.barista, *first.ImageID))
	if m, err := jpeg.DecodeConfig(bytes.NewReader(content)); err != nil || m.Width != 40 || m.Height != 30 {
		t.Errorf("ảnh đã lưu: %+v, %v", m, err)
	}

	second := must[Product](t)(f.SetProductImage(f.manager, plain.ID, 2, encodePNG(t, upright(30, 40))))
	if second.Version != 3 || *second.ImageID == *first.ImageID || f.images(t) != 1 {
		t.Errorf("sau khi đổi: %+v, còn %d ảnh", second, f.images(t))
	}
	_, err := f.ProductImage(f.manager, *first.ImageID)
	wantNotFound(t, err)

	// Sửa món không làm mất ảnh, và trả về mã ảnh đang có.
	in := productInput(plain.CategoryID, "Bạc xỉu đá", withID(item("M", 36000, 0), plain.Variants[0].ID))
	edited := must[Product](t)(f.UpdateProduct(f.manager, plain.ID, 3, in))
	if edited.ImageID == nil || *edited.ImageID != *second.ImageID {
		t.Errorf("sửa món làm đổi ảnh: %v", edited.ImageID)
	}

	bare := must[Product](t)(f.RemoveProductImage(f.manager, plain.ID, 4))
	if bare.ImageID != nil || bare.Version != 5 || f.images(t) != 0 {
		t.Errorf("sau khi bỏ: %+v, còn %d ảnh", bare, f.images(t))
	}
	// Không có gì để bỏ thì không có gì đổi.
	equal(t, "bỏ lần nữa", must[Product](t)(f.RemoveProductImage(f.manager, plain.ID, 5)), bare)
}

func TestProductImageConflicts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.withImage(t, f.coffee(t))
	photo := encodeJPEG(t, upright(20, 20))

	_, err := f.SetProductImage(f.manager, p.ID, 1, photo)
	wantConflict(t, err)
	_, err = f.RemoveProductImage(f.manager, p.ID, 1)
	wantConflict(t, err)
	_, err = f.SetProductImage(f.manager, uuid.New(), 1, photo)
	wantNotFound(t, err)
	_, err = f.RemoveProductImage(f.manager, uuid.New(), 1)
	wantNotFound(t, err)
	_, err = f.SetProductImage(f.manager, p.ID, 2, []byte("không phải ảnh"))
	wantInvalid(t, err, "image")
	equal(t, "món sau các lần bị từ chối", f.find(t, p.ID), p)

	// Form đang mở với version cũ không ghi đè lên món vừa đổi ảnh.
	in := productInput(p.CategoryID, "Tên khác", withID(item("M", 1000, 0), p.Variants[0].ID))
	_, err = f.UpdateProduct(f.manager, p.ID, 1, in)
	wantConflict(t, err)
}

// Hai người đổi ảnh cùng lúc từ cùng một version: đúng một người được.
func TestProductImageConcurrentChange(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.coffee(t)
	tx := f.begin(t)
	exec(t, tx, lockProduct, p.ID)
	change := func(w int) <-chan result[Product] {
		photo := encodeJPEG(t, upright(w, w))
		return async(func() (Product, error) { return f.SetProductImage(f.manager, p.ID, 1, photo) })
	}
	a, b := change(20), change(30)
	f.waitBlocked(t, 2)
	commit(t, tx)
	first, second := <-a, <-b
	if first.err != nil {
		first, second = second, first
	}
	if first.err != nil {
		t.Fatal(first.err)
	}
	wantConflict(t, second.err)
	equal(t, "món", f.find(t, p.ID), first.value)
}

func TestProductImageAudit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	first := f.withImage(t, f.coffee(t))
	second := f.withImage(t, first)
	must[Product](t)(f.RemoveProductImage(f.manager, first.ID, second.Version))
	must[Product](t)(f.RemoveProductImage(f.manager, first.ID, second.Version+1))

	type entry struct{ Before, After map[string]*uuid.UUID }
	rows, err := f.pool.Query(t.Context(),
		"SELECT before, after FROM audit_logs WHERE action = 'product.image' AND entity_id = $1 AND actor_id = $2 ORDER BY id", first.ID, f.managerID)
	if err != nil {
		t.Fatal(err)
	}
	got := must[[]entry](t)(pgx.CollectRows(rows, func(row pgx.CollectableRow) (e entry, err error) {
		var before, after []byte
		if err := row.Scan(&before, &after); err != nil {
			return e, err
		}
		return e, errors.Join(json.Unmarshal(before, &e.Before), json.Unmarshal(after, &e.After))
	}))
	id := func(v *uuid.UUID) map[string]*uuid.UUID { return map[string]*uuid.UUID{"image_id": v} }
	equal(t, "nhật ký", got, []entry{
		{id(nil), id(first.ImageID)}, {id(first.ImageID), id(second.ImageID)}, {id(second.ImageID), id(nil)},
	})
}

// Mỗi lúc chỉ một ảnh được giải mã; hết giờ chờ thì bỏ mà chưa ghi gì.
func TestImagesConvertedOneAtATime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.coffee(t)
	f.converting <- struct{}{}
	ctx, cancel := context.WithCancel(f.manager)
	photo := encodeJPEG(t, image.NewRGBA(image.Rect(0, 0, 9, 9)))
	waiting := async(func() (Product, error) { return f.SetProductImage(ctx, p.ID, 1, photo) })
	select {
	case r := <-waiting:
		t.Fatalf("không chờ lượt: %+v", r)
	default:
	}
	cancel()
	if r := <-waiting; !errors.Is(r.err, context.Canceled) {
		t.Errorf("lỗi = %v", r.err)
	}
	equal(t, "món", f.find(t, p.ID), p)
	<-f.converting
	f.withImage(t, p)
	if len(f.converting) != 0 {
		t.Error("lượt không được trả lại")
	}
}
