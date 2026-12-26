package menu

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

var errServer = &backend.Error{Code: "internal", Message: "Máy chủ đang gặp sự cố."}

// saveOther là các cách lưu một mục khác với món đang bấm công tắc.
var saveOther = map[string]func(*testing.T, *ui.Tester){
	"món": func(t *testing.T, tt *ui.Tester) {
		edit(t, tt, "Bạc xỉu")
		enter(t, tt, "Tên món", "Bạc xỉu đá")
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, "Đã lưu Bạc xỉu đá")
	},
	"danh mục": func(t *testing.T, tt *ui.Tester) {
		click(t, tt, "Cà phê")
		click(t, tt, "Sửa danh mục")
		enter(t, tt, "Tên danh mục", "Cà phê máy")
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, "Đã lưu Cà phê máy")
	},
	"nhóm": func(t *testing.T, tt *ui.Tester) {
		editGroup(t, tt, "Topping")
		enter(t, tt, "Tên nhóm", "Topping thêm")
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, "Đã lưu Topping thêm")
		click(t, tt, "Món")
	},
}

// Lưu mục khác thì công tắc vừa bấm vẫn đúng, dù danh sách chưa tải lại được.
func TestSavingKeepsSoldOutOfOthers(t *testing.T) {
	for name, save := range saveOther {
		for reload, prepare := range map[string]func(*backend.Fake){
			"tải lại lỗi":  func(f *backend.Fake) { f.Fail("GetMenu", errServer) },
			"tải lại chậm": func(f *backend.Fake) { f.Hold("GetMenu") },
		} {
			t.Run(name+"/"+reload, func(t *testing.T) {
				f, tt := open(t, client.RoleManager)
				click(t, tt, "Hết hàng: Đen đá")
				waitCalls(t, tt, f, "SetProductAvailability", 1)
				settle(tt)
				prepare(f)
				save(t, tt)
				settle(tt)
				if !switchOn(t, tt, "Đen đá") {
					t.Error("server đã ghi hết hàng mà công tắc tắt")
				}
				if name != "món" && switchOn(t, tt, "Bạc xỉu") {
					t.Error("công tắc của món khác bị bật")
				}
			})
		}
	}
}

// settle để các kết quả đang trên đường về kịp hiện ra.
func settle(tt *ui.Tester) {
	for range 5 {
		time.Sleep(4 * time.Millisecond)
		tt.Frame()
	}
}

// Lần bấm bị lỗi thì về đúng trạng thái server đã xác nhận, không phải trạng thái lúc mở màn.
func TestFailedTapReturnsToConfirmedState(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	click(t, tt, "Hết hàng: Đen đá")
	waitCalls(t, tt, f, "SetProductAvailability", 1)
	settle(tt)
	release := f.Hold("SetProductAvailability")
	click(t, tt, "Hết hàng: Đen đá")
	f.Fail("GetMenu", errServer)
	saveOther["món"](t, tt)
	f.Fail("SetProductAvailability", errServer)
	release()
	uitest.WaitText(t, tt, "Chưa đổi được Đen đá")
	tt.Frame()
	if !switchOn(t, tt, "Đen đá") {
		t.Error("công tắc không về trạng thái server đã xác nhận")
	}
}

// Bấm hai lần liền: lần đầu đã được xác nhận thì lần sau lỗi phải về trạng thái đó, dù vừa lưu mục khác.
func TestSecondTapFailsAfterFirstConfirmed(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	first := f.Hold("SetProductAvailability")
	click(t, tt, "Hết hàng: Đen đá")
	click(t, tt, "Hết hàng: Đen đá")
	waitCalls(t, tt, f, "SetProductAvailability", 1)
	second := f.Hold("SetProductAvailability")
	first()
	waitCalls(t, tt, f, "SetProductAvailability", 2)
	f.Fail("GetMenu", errServer)
	saveOther["món"](t, tt)
	f.Fail("SetProductAvailability", errServer)
	second()
	uitest.WaitText(t, tt, "Chưa đổi được Đen đá")
	tt.Frame()
	if !switchOn(t, tt, "Đen đá") {
		t.Error("công tắc không về trạng thái server đã xác nhận ở lần bấm đầu")
	}
}

// Danh sách được đọc trước khi server xác nhận công tắc thì không ghi đè công tắc.
func TestSettledSwitchSurvivesOlderLoad(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	release := f.Hold("GetMenu")
	saveOther["món"](t, tt)
	uitest.WaitFor(t, tt, "lần tải lại", func() bool { return len(f.Calls("GetMenu")) == 2 })
	click(t, tt, "Hết hàng: Đen đá")
	waitCalls(t, tt, f, "SetProductAvailability", 1)
	settle(tt)
	old := sample()
	old.Products[0].Name = "Bản cũ"
	f.SetMenu(old)
	release()
	uitest.WaitText(t, tt, "Bản cũ")
	if !switchOn(t, tt, "Đen đá") {
		t.Error("danh sách cũ ghi đè công tắc vừa được xác nhận")
	}
}

// Chỉ lần tải mới nhất được hiện, kể cả khi lần cũ trả lời sau.
func TestOlderLoadIsIgnored(t *testing.T) {
	named := func(name string) client.Menu {
		m := sample()
		m.Products[1].Name, m.Products[0].Version = name, 9
		return m
	}
	t.Run("tải lại", func(t *testing.T) {
		f, tt := open(t, client.RoleManager)
		first := f.Hold("GetMenu")
		saveOther["món"](t, tt)
		uitest.WaitFor(t, tt, "lần tải 2", func() bool { return len(f.Calls("GetMenu")) == 2 })
		second := f.Hold("GetMenu")
		click(t, tt, "Đen đá")
		enter(t, tt, "Mô tả", "Đậm")
		click(t, tt, "Lưu")
		uitest.WaitFor(t, tt, "lần tải 3", func() bool { return len(f.Calls("GetMenu")) == 3 })
		f.SetMenu(named("Bản cũ"))
		first()
		settle(tt)
		missing(t, tt, "Bản cũ")
		f.SetMenu(named("Bản mới"))
		second()
		uitest.WaitText(t, tt, "Bản mới")
	})
	t.Run("tải bản mới", func(t *testing.T) {
		f, tt := open(t, client.RoleManager)
		edit(t, tt, "Bạc xỉu")
		enter(t, tt, "Tên món", "Bạc xỉu đá")
		f.SetMenu(named("Đen đá"))
		first := f.Hold("GetMenu")
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, "vừa được người khác sửa")
		uitest.WaitFor(t, tt, "lần tải 2", func() bool { return len(f.Calls("GetMenu")) == 2 })
		second := f.Hold("GetMenu")
		click(t, tt, "Tải bản mới")
		uitest.WaitFor(t, tt, "lần tải 3", func() bool { return len(f.Calls("GetMenu")) == 3 })
		f.SetMenu(named("Bản mới"))
		second()
		uitest.WaitText(t, tt, "Bản mới")
		f.SetMenu(named("Bản cũ"))
		first()
		settle(tt)
		missing(t, tt, "Bản cũ")
	})
}

// Một yêu cầu rơi trong khi vẫn còn mạng: không có lúc nào "có mạng lại", nên màn hình phải tự đọc lại.
func TestDroppedRequestReloads(t *testing.T) {
	soldOut := sample()
	soldOut.Products[1].SoldOut = true
	drop := func(t *testing.T) (*backend.Fake, *ui.Tester) {
		t.Helper()
		f, tt := open(t, client.RoleManager)
		f.SetMenu(soldOut) // Server đã ghi, chỉ câu trả lời bị mất.
		f.Fail("SetProductAvailability", backend.ErrOffline)
		return f, tt
	}
	t.Run("đọc lại ngay", func(t *testing.T) {
		f, tt := drop(t)
		click(t, tt, "Hết hàng: Đen đá")
		uitest.WaitText(t, tt, "Chưa đổi được Đen đá")
		waitCalls(t, tt, f, "GetMenu", 2)
		uitest.WaitFor(t, tt, "trạng thái thật", func() bool { return switchOn(t, tt, "Đen đá") })
		missing(t, tt, "Danh sách có thể đã cũ")
	})
	t.Run("lỗi thì hẹn lại", func(t *testing.T) {
		f, tt := drop(t)
		f.Fail("GetMenu", backend.ErrOffline)
		click(t, tt, "Hết hàng: Đen đá")
		waitCalls(t, tt, f, "GetMenu", 2)
		settle(tt)
		shows(t, tt, "Danh sách có thể đã cũ")
		tt.Advance(reloadEvery)
		waitCalls(t, tt, f, "GetMenu", 3)
		settle(tt)

		// Lần sau chỉ được hẹn khi lần này xong, nên các lần tải không dồn lại.
		release := f.Hold("GetMenu")
		tt.Advance(reloadEvery)
		waitCalls(t, tt, f, "GetMenu", 4)
		for range 3 {
			tt.Advance(reloadEvery)
			settle(tt)
		}
		waitCalls(t, tt, f, "GetMenu", 4)
		f.Fail("GetMenu", nil)
		release()
		uitest.WaitFor(t, tt, "trạng thái thật", func() bool { return switchOn(t, tt, "Đen đá") })
		missing(t, tt, "Danh sách có thể đã cũ")
		tt.Advance(3 * reloadEvery)
		settle(tt)
		waitCalls(t, tt, f, "GetMenu", 4)
	})
}

// Đang mất mạng thì chờ có mạng lại rồi tải ngay, không gọi vô ích.
func TestStaleListReloadsWhenBackOnline(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	for _, op := range []string{"SetProductAvailability", "GetMenu", "GetMeta"} {
		f.Fail(op, backend.ErrOffline)
	}
	click(t, tt, "Hết hàng: Đen đá")
	uitest.WaitText(t, tt, "Mất kết nối")
	settle(tt)
	n := len(f.Calls("GetMenu"))
	tt.Advance(3 * reloadEvery)
	settle(tt)
	if got := len(f.Calls("GetMenu")); got != n {
		t.Errorf("mất mạng mà vẫn tải thêm %d lần", got-n)
	}
	soldOut := sample()
	soldOut.Products[1].SoldOut = true
	f.SetMenu(soldOut)
	f.Fail("GetMenu", nil)
	f.Fail("GetMeta", nil)
	if _, err := f.GetMeta(t.Context()); err != nil {
		t.Fatal(err)
	}
	uitest.WaitFor(t, tt, "trạng thái thật", func() bool { return switchOn(t, tt, "Đen đá") })
	missing(t, tt, "Danh sách có thể đã cũ")
}

// Lỗi khác của server, như món vừa bị xóa khỏi menu, cũng phải đọc lại mới biết trạng thái thật.
func TestRefusedTapReloads(t *testing.T) {
	f, tt := open(t, client.RoleBarista)
	m := sample()
	m.Products[1].Active = false
	f.SetMenu(m)
	click(t, tt, "Hết hàng: Đen đá")
	uitest.WaitText(t, tt, "Chưa đổi được Đen đá")
	uitest.WaitFor(t, tt, "món biến mất", func() bool { _, ok := tt.AccessByRole(ui.RoleSwitch, "Hết hàng: Đen đá"); return !ok })
}

// Lời báo lỗi hiện lâu, nên không được che nút "Thử lại" mà nó nhắc đến.
func TestToastLeavesRetryFree(t *testing.T) {
	for _, size := range [][2]float32{{1280, 800}, {1024, 720}} {
		for _, detail := range []bool{false, true} {
			f := fake(sample(), client.RoleManager)
			tt := uitest.New(t, app(f))
			tt.Resize(size[0], size[1])
			uitest.WaitText(t, tt, "Bạc xỉu")
			if detail {
				edit(t, tt, "Bạc xỉu")
			}
			f.Fail("SetProductAvailability", backend.ErrOffline)
			f.Fail("GetMenu", backend.ErrOffline)
			click(t, tt, "Hết hàng: Đen đá")
			uitest.WaitText(t, tt, "Chưa đổi được Đen đá")
			uitest.WaitText(t, tt, "Danh sách có thể đã cũ")
			tt.Advance(time.Second)
			toast, _ := tt.Find("Chưa đổi được Đen đá")
			for _, name := range []string{"Thử lại", "Lưu", "Hủy", "Đóng", "Hết hàng: Đen đá"} {
				a, ok := tt.AccessNamed(name)
				if !ok {
					continue
				}
				if b := a.Bounds; b.Y < toast.Y+toast.H+40 && toast.Y < b.Y+b.H+16 && b.X < toast.X+toast.W+16 && toast.X < b.X+b.W+16 {
					t.Errorf("%v, chi tiết mở = %v: lời báo %v đè %q %v", size, detail, toast, name, b)
				}
			}
			n := len(f.Calls("GetMenu"))
			click(t, tt, "Thử lại")
			uitest.WaitFor(t, tt, "tải lại", func() bool { return len(f.Calls("GetMenu")) > n })
		}
	}
}
