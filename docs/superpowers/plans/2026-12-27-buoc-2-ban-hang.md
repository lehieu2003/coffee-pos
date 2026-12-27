# Bước 2: Bán hàng Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Thu ngân bán được một đơn từ chọn món đến thu tiền và in hóa đơn; mất mạng hay bấm nhiều lần không tạo đơn hoặc thanh toán trùng; chốt ca biết ngay két thừa hay thiếu.

**Architecture:** Server tính tiền và giữ mọi đơn. Giỏ hàng nằm trên máy cho đến khi thu tiền. Mỗi việc ghi mang một `Idempotency-Key`, được lưu cùng transaction với kết quả, nên gửi lại thì nhận đúng kết quả cũ. Server báo thay đổi qua SSE; app chỉ dùng nó làm tín hiệu để tải lại.

**Tech Stack:** như bước 1. Thêm ở desktop: `golang.org/x/image` (vẽ hóa đơn), `rsc.io/qr` (mã QR), font Be Vietnam Pro (OFL) nhúng trong app.

**Spec:** `docs/superpowers/specs/2026-12-26-coffee-pos-design.md` (mục 2, 4, 5, 6.1, 6.2, 6.6, 6.8, 8, 9, 14; UC-02, UC-04 đến UC-07)

## Global Constraints

Mọi quy tắc trong `AGENTS.md` vẫn áp dụng. Thêm:

- Server luôn tự tính tiền. Số tiền app gửi lên chỉ để đối chiếu; lệch thì từ chối, không tự sửa.
- `createOrder`, `payOrder`, `cancelOrder` và mọi việc ghi về ca bắt buộc header `Idempotency-Key` (UUID). Cùng khóa và cùng nội dung thì trả đúng kết quả cũ; cùng khóa nhưng khác nội dung thì `idempotency_conflict`.
- Tên món, size, tùy chọn và giá được chép vào đơn khi tạo. Đổi menu sau đó không đổi đơn cũ.
- Ngày bán hàng và mã đơn tính theo `Asia/Ho_Chi_Minh`.
- Mỗi đơn trả đủ một lần bằng một phương thức. **Không có hoàn tiền:** đơn đã thanh toán thì không hủy, không sửa, không hoàn, kể cả với quản lý.
- Bước này không có giảm giá. Giảm giá chỉ đến từ mã QR trong tài khoản khách, làm ở bước 4.
- Chuyển khoản là bản demo: QR không phải mã ngân hàng, chữ "DEMO" luôn hiện, và thanh toán được đánh dấu `demo` trong database.
- Phải có ca đang mở mới thu tiền được. Số tiền đáng có trong két không được trả về cho đến khi đã ghi lần đếm đầu tiên.
- Mọi việc ở bước này chạy được khi quán không có Internet. Không phụ thuộc nơi đặt server.
- Không chép code, ảnh hay giao diện từ open-pos.
- In lỗi không ảnh hưởng đơn.
- Hóa đơn công khai không chứa tên thu ngân, số điện thoại hay email của khách.

## Review Focus

1. Thu tiền xong nhưng mất câu trả lời, thu ngân bấm lại hoặc tắt mở app rồi bấm lại: chỉ có một đơn, một thanh toán → Task 2, 5, 7.
2. Giá đổi hoặc món hết hàng khi giỏ đang mở: app nói rõ món nào, tổng mới bao nhiêu, và giữ nguyên giỏ → Task 2, 6.
3. Thu nhầm thì không sửa được, nên màn thu tiền phải cho xem lại đủ món và tổng, và một lần bấm nhầm hay giữ phím không được thu tiền → Task 7.
4. Thanh toán demo lọt vào môi trường thật hoặc bị tính là tiền thật → Task 2, 8.
5. Đơn lúc 23:59 và 00:01 giờ Việt Nam: mã đánh lại từ `001`, tra cứu đúng ngày → Task 2, 9.

## Quyết định thiết kế

| Việc | Cách làm |
|---|---|
| Tiền mặt | Một yêu cầu `createOrder` kèm `payment`: tạo đơn và ghi tiền trong một transaction, không để lại đơn dở |
| Chuyển khoản demo | `createOrder` tạo đơn `PENDING_PAYMENT` để có mã; màn hình hiện QR minh họa với chữ "DEMO"; thu ngân bấm xác nhận thì `payOrder`. "Quay lại sửa" hủy đơn đó và giữ giỏ |
| Bật tắt demo | Biến `TRANSFER_MODE` của server: `off` (mặc định) hoặc `demo`. Khi `off`, app không có nút chuyển khoản và server từ chối. Khi có đối tác thật thì thêm một giá trị mới |
| Nội dung QR demo | Chữ `COFFEE POS DEMO <mã đơn> <số tiền>`, app ngân hàng không đọc thành lệnh chuyển tiền |
| Chỗ cho giảm giá | `orders.discount` có sẵn và bằng 0, để bước 4 thêm mã giảm giá mà không đổi cách tính tổng |
| Giỏ hàng | Lưu thành file trên máy theo máy chủ và người dùng, kèm khóa của lần gửi chưa rõ kết quả |
| Máy in | Cài trên từng máy bán, không lưu ở server |
| Trang hóa đơn | `GET /r/{token}`, token ngẫu nhiên 128 bit, HTML do server trả. Hóa đơn chỉ in QR khi cài đặt có `public_url`, vì khách chỉ mở được khi đã bật đường hầm |
| Lưu chờ | Giữ trên máy bán, tối đa 20 giỏ; mọi người dùng máy đó đều thấy. Không giữ giá, mở lại thì báo giá lại |
| Mã tắt | Chữ đầu của từng từ, bỏ dấu, viết hoa; tính ở app, không lưu. Hai món trùng mã thì cả hai cùng hiện |
| Chốt ca | `OPEN → COUNTING → CLOSED`, không quay lại. Mỗi lần đếm là một dòng chỉ ghi thêm |

## Cấu trúc file

```text
server/internal/db/migrations/00004_orders.sql
server/internal/idempotency/        chạy một việc ghi đúng một lần
server/internal/order/              tính tiền, tạo, thu tiền, hủy, tra cứu
server/internal/settings/           thông tin quán
server/internal/shift/              ca làm việc, đếm két
server/internal/receipt/            trang hóa đơn công khai
server/internal/events/             LISTEN/NOTIFY và SSE
desktop/internal/cart/              giỏ hàng, lưu trên máy, khóa chống trùng
desktop/internal/receipt/           vẽ hóa đơn thành ảnh
desktop/internal/printer/           ESC/POS qua TCP
desktop/internal/screens/{sell,orders,shift,settings}/
```

## Chia việc cho worker Orca

| Đợt | Task | Ghi chú |
|---|---|---|
| 1 | 1 | Chốt hợp đồng và schema trước, vì mọi phần dựa vào đây |
| 2 | 2, 3, 5 | Song song |
| 3 | 4, 8, 10 | 4 cần 5; 8 cần 3 và 5; 10 cần 2 |
| 4 | 6, 11 | 6 cần 4; 11 cần 10 |
| 5 | 7 | Cần 6 |
| 6 | 9 | Cần 7 và 8 |
| 7 | 12 | Kiểm tra toàn bộ |

Tối đa 3 worker. Mỗi PR được một worker khác review. Task 6 đến 9 và Task 11 bắt buộc dùng skill `ui-ux-pro-max`.

---

### Task 1: Hợp đồng API và schema

**Files:**
- Modify: `api/openapi.yaml`, code sinh ra, `api/openapi_test.go`, `server/internal/auth/permission.go`, `server/internal/apierr/apierr.go`
- Create: `server/internal/db/migrations/00004_orders.sql`
- Test: `server/internal/db/db_test.go`

**Interfaces:**
- Produces: các operation sau. Server trả `not_implemented` cho đến khi task tương ứng xong.

| operationId | Đường dẫn | Quyền |
|---|---|---|
| `quoteOrder` | `POST /v1/orders/quote` → `lines[]`, `subtotal`, `discount`, `total` | `orders.sell` |
| `createOrder` | `POST /v1/orders` | `orders.sell` |
| `payOrder` | `POST /v1/orders/{id}/payment` | `orders.sell` |
| `cancelOrder` | `POST /v1/orders/{id}/cancel` `reason` | `orders.sell` |
| `listOrders` | `GET /v1/orders?from=&to=&number=&status=&payment_status=&cursor=` → `orders[]`, `next_cursor?` | `orders.read` |
| `getOrder` | `GET /v1/orders/{id}` | `orders.read` |
| `getSettings`, `updateSettings` | `GET`, `PUT /v1/settings` | `orders.read`, `settings.manage` |
| `getCurrentShift` | `GET /v1/shifts/current` → `shift?` | `shifts.operate` |
| `openShift` | `POST /v1/shifts` `opening_cash` | `shifts.operate` |
| `addCashMovement` | `POST /v1/shifts/{id}/movements` `kind` (`in`, `out`), `amount`, `reason` | `shifts.operate` |
| `countShift` | `POST /v1/shifts/{id}/counts` `counted_cash` | `shifts.operate` |
| `closeShift` | `POST /v1/shifts/{id}/close` `count_id`, `note?` | `shifts.operate` |
| `listShifts` | `GET /v1/shifts?from=&to=&cursor=` | `shifts.read` |
| `streamEvents` | `GET /v1/events` (`text/event-stream`) | đăng nhập |

Quyền mới: thu ngân có `orders.sell`, `orders.read`, `shifts.operate`; quản lý có tất cả. Barista và giao đồ nhận `orders.read` ở bước 3.

Schema chính:
- `OrderInput`: `lines[]` 1–50 dòng (`variant_id`, `modifier_ids[]`, `quantity` 1–99, `note` tối đa 200 ký tự), `expected_total`, `payment?`.
- `PaymentInput`: `method` (`cash`, `transfer`), `tendered?` (bắt buộc với `cash`, ít nhất bằng tổng).
- `Order`: `id`, `number`, `business_day`, `status`, `payment_status`, `lines[]`, `subtotal`, `discount`, `total`, `payment?` (`method`, `demo`, `amount`, `tendered`, `change`, `confirmed_by`, `paid_at`), `created_by`, `created_at`, `cancel_reason?`, `receipt_path?`, `demo_qr?` (chỉ khi chờ thanh toán và `TRANSFER_MODE=demo`).
- `OrderLine`: `id`, `product_name`, `variant_name`, `unit_price` (đã gồm tùy chọn), `quantity`, `modifiers[]` (`group_name`, `name`, `price`), `note`, `discount`, `total`.
- `Settings`: `shop_name`, `address`, `phone`, `receipt_footer`, `public_url` (rỗng hoặc `https://`), `version`, và `transfer_mode` chỉ đọc.
- `Shift`: `id`, `status` (`OPEN`, `COUNTING`, `CLOSED`), `opened_by`, `opened_at`, `opening_cash`, `movements[]`, `counts[]` (`id`, `counted_cash`, `counted_by`, `counted_at`), `closed_by?`, `closed_at?`, `note?`, và `result?` (`cash_sales`, `transfer_demo`, `expected_cash`, `difference`) chỉ có từ lần đếm đầu tiên.
- Mã lỗi mới: `shift_required`, `shift_already_open`, `shift_has_pending_orders`, `note_required`, `idempotency_conflict`, `total_changed`, `item_unavailable`, `transfer_disabled`, `invalid_state`, `already_paid`. `field` chỉ đúng dòng, như `lines[1]`.

Bảng: `orders`, `order_items`, `order_item_modifiers`, `payments` (có `shift_id`), `shifts`, `shift_movements`, `shift_counts`, `order_counters` (`business_day`, `last_number`), `settings` (đúng một dòng), `idempotency_keys` (`actor_id`, `key`, `operation`, `request_hash`, `response` jsonb, `created_at`; khóa chính `actor_id, key`). Ràng buộc: `(business_day, number)` duy nhất; `payments.order_id` duy nhất; `receipt_token` duy nhất; `total = subtotal - discount >= 0`; đơn đã có thanh toán không thể sang `CANCELLED` (trigger); dòng trong `payments`, `shift_movements`, `shift_counts` không sửa, không xóa được; chỉ một ca chưa `CLOSED`. `orders.customer_id` để bước 4 thêm.

- [ ] **Step 1: Viết test** `TestOperations` với bảng trên, `TestWriteOperationsRequireIdempotencyKey`, `TestOrderConstraints` (mỗi ràng buộc một trường hợp vi phạm). Chạy, mong đợi FAIL.
- [ ] **Step 2: Viết `openapi.yaml`, migration, quyền và mã lỗi**; `make generate`. Chạy lại, mong đợi PASS, gồm `TestEveryOperationEnforcesPermission`.
- [ ] **Step 3: Kiểm tra** `make check` và `make migrations-check` thoát 0: bản server trước vẫn chạy trên schema mới.
- [ ] **Step 4: Commit** `feat(api): define orders and settings contract`

### Task 2: Đơn hàng và thanh toán trên server

**Files:**
- Create: `server/internal/idempotency/`, `server/internal/order/`, `server/internal/httpapi/order.go`
- Test: test cùng tên trong từng package, `server/internal/httpapi/order_test.go`

**Interfaces:**
- Produces:
  - `idempotency.Do[T any](ctx context.Context, pool *pgxpool.Pool, key uuid.UUID, operation string, request any, fn func(pgx.Tx) (T, error)) (T, error)`: chỉ lưu khi `fn` thành công; yêu cầu đồng thời cùng khóa chờ yêu cầu đầu.
  - `order.Price(lines []PricedLine) Totals`: hàm thuần, không đọc database.
  - `order.NewService(pool) *Service` với `Quote`, `Create`, `Pay`, `Cancel`, `Get`, `List`.
  - `config.Config.TransferMode` đọc từ `TRANSFER_MODE`; giá trị lạ thì server không khởi động.

- [ ] **Step 1: Test `Price`:** giá size cộng giá tùy chọn, nhân số lượng; 50 dòng × 99 ly giá cao nhất không tràn số; đơn 0đ. Thêm fuzz: tổng các dòng luôn bằng tổng đơn.
- [ ] **Step 2: Test tạo đơn:** `TestCreateOrderSnapshotsMenu`, `TestCreateOrderRejectsSoldOut` (món và tùy chọn), `TestCreateOrderChecksModifierGroups` (ít hơn `min_select`, nhiều hơn `max_select`, tùy chọn của món khác), `TestCreateOrderTotalChanged`, `TestNumberRestartsAtMidnightVietnam` (23:59:59 và 00:00:00), `TestConcurrentOrdersGetDistinctNumbers` (50 đơn).
- [ ] **Step 3: Test chống trùng:** `TestSameKeyReturnsSameOrder` (20 yêu cầu đồng thời, một đơn, một thanh toán, cùng phản hồi), `TestSameKeyDifferentBody`, `TestFailedRequestDoesNotUseKey`, `TestTwoKeysOnePayment` (`already_paid`), `TestKeyOfAnotherStaff`.
- [ ] **Step 4: Test thu tiền và hủy:** khách đưa thiếu bị từ chối; tiền thừa đúng; đơn 0đ thu được bằng tiền mặt; `TestPaidOrderCannotBeCancelled` với mọi vai trò và cả khi sửa thẳng database; hủy và thu tiền đồng thời chỉ một việc thành công; hủy có lý do và nhật ký.
  Thêm về ca: không có ca mở hoặc ca đang đếm thì `shift_required`; thu tiền và bắt đầu đếm đồng thời thì thanh toán hoặc nằm trong số đáng có, hoặc bị từ chối.
- [ ] **Step 5: Test chuyển khoản demo:** `off` thì `transfer_disabled` và không có `demo_qr`; `demo` thì thanh toán có `demo = true`; tiền mặt luôn có `demo = false`; đổi từ `demo` sang `off` khi còn đơn chờ thì đơn đó vẫn thu tiền mặt được.
- [ ] **Step 6: Chạy test, thấy FAIL, viết code, thấy PASS.** Khóa đơn trước khi đổi trạng thái. Xóa khóa chống trùng cũ hơn 7 ngày trong tác vụ dọn dẹp hiện có.
- [ ] **Step 7: Commit** `feat(server): add orders and payments`

### Task 3: Trang hóa đơn và thông tin quán

**Files:**
- Create: `server/internal/receipt/`, `server/internal/settings/`, `server/internal/httpapi/settings.go`
- Test: test cùng tên

**Interfaces:**
- Consumes: schema của Task 1. Test tự ghi đơn vào database, không chờ Task 2.
- Produces: `receipt.Handler(pool) http.Handler` cho `GET /r/{token}`; `settings.NewService(pool)` với `Get`, `Update`, dùng `version` như menu.

- [ ] **Step 1: Test trang hóa đơn:** có tên quán, món, tổng, phương thức; thanh toán demo ghi rõ "Chuyển khoản (demo)"; tên món chứa HTML được thoát; không có tên nhân viên; token sai trả 404 giống hệt token không tồn tại; có `Cache-Control: no-store`, `noindex` và CSP không cho chạy script; log không ghi token.
- [ ] **Step 2: Test thông tin quán:** sửa có nhật ký, `version_conflict`, thu ngân đọc được nhưng không sửa được.
- [ ] **Step 3: Viết code cho đến khi PASS.** Trang dùng được trên điện thoại 360px, sáng và tối, không tải gì từ bên ngoài.
- [ ] **Step 4: Commit** `feat(server): add public receipts and shop settings`

### Task 4: Cập nhật tức thời

**Files:**
- Create: `server/internal/events/`, `server/internal/httpapi/events.go`, `desktop/internal/backend/events.go`
- Modify: các chỗ ghi menu, đơn, cài đặt trên server; màn Menu
- Test: `server/internal/events/events_test.go`, `desktop/internal/backend/events_test.go`

**Interfaces:**
- Produces: server `events.Notify(ctx, tx pgx.Tx, topic string) error` với topic `menu`, `orders`, `settings`, `shifts`; desktop `(*Session).OnChange(topic string, fn func())`, gọi trên luồng chính, tự hủy khi màn đóng. Kết nối lại thì mọi topic được gọi một lần.

- [ ] **Step 1: Test server:** sự kiện chỉ đến sau khi commit, rollback thì không có; nhận được sự kiện từ một tiến trình server khác; khóa tài khoản hoặc đăng xuất thì luồng đóng trong 15 giây; client đọc chậm không làm nghẽn người khác; server tắt trong 5 giây dù còn luồng đang mở.
- [ ] **Step 2: Test desktop:** đứt thì nối lại với thời gian chờ tăng dần có ngẫu nhiên, tối đa 30 giây; nhiều sự kiện dồn dập chỉ gọi tải lại một lần mỗi 300 ms; đăng xuất thì ngừng nối.
- [ ] **Step 3: Viết code cho đến khi PASS.** Dữ liệu sự kiện chỉ có topic, không có nội dung đơn. Kiểm tra qua Caddy thật bằng `make local-up`.
- [ ] **Step 4: Commit** `feat: push changes to desktop`

### Task 5: Giỏ hàng và gọi API ở desktop

**Files:**
- Create: `desktop/internal/cart/`
- Modify: `desktop/internal/backend/{backend,api,fake}.go`
- Test: `desktop/internal/cart/cart_test.go`, `desktop/internal/backend/backend_test.go`

**Interfaces:**
- Produces:
  - `backend.API` thêm một hàm cho mỗi operation của Task 1; việc ghi nhận thêm `key uuid.UUID`. `Fake` làm đúng theo khóa: gửi lại cùng khóa trả kết quả cũ.
  - `cart.Open(path string, server string, staff client.ID) (*Cart, error)`; `(*Cart).Lines() []Line`, `Add(Line)`, `SetQuantity(i, n int)`, `Replace(i int, Line)`, `Remove(i int)`, `Clear()`, `Input(expectedTotal int64) client.OrderInput`.
  - `(*Cart).Hold(note string) error`, `Held() []Held`, `Resume(id uuid.UUID) error`, `DropHeld(id uuid.UUID) error`.
  - `(*Cart).Begin(input client.OrderInput) (key uuid.UUID, err error)`: ghi khóa xuống đĩa trước khi gửi; gọi lại với cùng nội dung thì trả khóa cũ. `(*Cart).Settle()` xóa khóa khi đã biết chắc kết quả. `(*Cart).Pending() (client.OrderInput, uuid.UUID, bool)`.

- [ ] **Step 1: Test giỏ hàng:** hai lần thêm món giống hệt thì cộng số lượng, khác tùy chọn hoặc ghi chú thì thành dòng riêng; tắt mở app còn nguyên; người khác đăng nhập không thấy; file hỏng thì bắt đầu giỏ trống và giữ bản hỏng lại để xem; ghi file bằng cách đổi tên, quyền `0600`.
  Lưu chờ: cất rồi lấy lại đủ món và ghi chú; lấy lại khi giỏ hiện tại có món thì giỏ đó được cất; đang có khóa chưa rõ kết quả thì không cất được; giỏ thứ 21 bị từ chối và giỏ hiện tại còn nguyên.
- [ ] **Step 2: Test khóa:** `TestPendingSurvivesRestart`; đổi giỏ khi đang có khóa chưa rõ kết quả thì bị từ chối; không ghi được đĩa thì `Begin` trả lỗi và không gửi gì.
- [ ] **Step 3: Viết code cho đến khi PASS.**
- [ ] **Step 4: Commit** `feat(desktop): add cart and order client`

### Task 6: Màn hình bán hàng

**Files:**
- Create: `desktop/internal/screens/sell/`
- Modify: `desktop/internal/app/app.go`, `design-system/coffee-pos/MASTER.md`
- Test: `desktop/internal/screens/sell/sell_test.go`

**Interfaces:**
- Consumes: `cart.Cart`, `backend.API`, `Session.OnChange`.
- Produces: `sell.View(api backend.API, session *backend.Session, carts cart.Store) func()`; nút thu tiền gọi `pay.Open` của Task 7, trước đó bị khóa.

Bố cục theo mục 5 của spec: bên trái là ô tìm, danh mục và lưới món; bên phải là đơn đang nhập, luôn thấy tổng và nút thu tiền. Thu ngân vào app là thấy màn này đầu tiên.

- [ ] **Step 1: Viết test:** món chỉ có một size và không có nhóm bắt buộc thì bấm một lần là vào giỏ; món còn lại mở khung chọn size, tùy chọn, số lượng, ghi chú; chưa đủ `min_select` thì nói rõ còn thiếu nhóm nào; món hết hàng thấy được nhưng không bấm được, và có chữ "Hết hàng"; tìm không dấu; gõ `cpsd` ra Cà phê sữa đá; ô món hiện số lượng đang có trong giỏ; `/` vào ô tìm, `F9` mở thu tiền, không chạy khi hộp thoại đang mở.
  Lưu chờ: nút khóa khi giỏ trống; danh sách hiện giờ, số món, ghi chú; xóa phải hỏi lại. Chưa mở ca thì nút thu tiền khóa, kèm nút đến màn Ca.
- [ ] **Step 2: Test tiền:** tổng lấy từ `quoteOrder`; trong lúc chờ báo giá thì nút thu tiền khóa; báo giá cũ về muộn bị bỏ; `item_unavailable` và `total_changed` chỉ đúng dòng, giữ nguyên giỏ.
- [ ] **Step 3: Test mất mạng:** vẫn thêm, sửa giỏ được, nút thu tiền khóa kèm lý do, có mạng lại thì tự báo giá.
- [ ] **Step 4: Viết code cho đến khi PASS.** Lưới dùng được bằng cảm ứng, chuột và bàn phím; 200 món cuộn không giật. Chụp 1280×800, 1024×720, sáng và tối.
- [ ] **Step 5: Commit** `feat(desktop): add sell screen`

### Task 7: Thu tiền

**Files:**
- Create: `desktop/internal/screens/sell/pay/`
- Test: `desktop/internal/screens/sell/pay/pay_test.go`

**Interfaces:**
- Produces: `pay.Open(c *ui.Context, o pay.Options)`; `pay.Options` có `API`, `Cart`, `Quote client.Quote`, `Done func(client.Order)`.

- [ ] **Step 1: Test tiền mặt:** xem lại được đủ món và tổng ngay trên màn thu tiền, có câu "Thu rồi thì không hủy hay sửa được"; giữ Enter từ màn trước không thu tiền; gợi ý "đúng số tiền" và các mệnh giá lớn hơn gần nhất; tiền thừa hiện ngay khi gõ; chưa đủ thì nút khóa; bấm hai lần chỉ gửi một lần; xong thì hiện mã đơn lớn và tiền thừa cho đến khi thu ngân bấm "Đơn mới".
- [ ] **Step 2: Test chuyển khoản demo:** chữ "DEMO – chưa nhận tiền thật" luôn thấy cạnh QR; có số tiền và mã đơn; bấm xác nhận thì đơn đã trả; "Quay lại sửa" hủy đơn và giữ giỏ; `transfer_mode` là `off` thì không có nút chuyển khoản.
- [ ] **Step 3: Test không rõ kết quả:** `TestLostAnswerThenRetry` và `TestLostAnswerThenRestart`: server đã ghi, app mất trả lời, gửi lại cùng khóa thì nhận đúng đơn cũ. Trong lúc chưa rõ thì không sửa được giỏ, và màn hình nói "Chưa rõ đã thu tiền hay chưa", không nói "thất bại".
- [ ] **Step 4: Viết code cho đến khi PASS.** QR quét được bằng một thư viện đọc QR trong test, ở cả nền sáng và tối.
- [ ] **Step 5: Commit** `feat(desktop): add checkout`

### Task 8: Hóa đơn, máy in và cài đặt

**Files:**
- Create: `desktop/internal/receipt/`, `desktop/internal/printer/`, `desktop/internal/screens/settings/`
- Modify: `desktop/internal/app/{app,config}.go`
- Test: test cùng tên

**Interfaces:**
- Produces: `receipt.Render(o client.Order, shop client.Settings, width int, reprint bool) *image.Gray`; `printer.Print(ctx context.Context, address string, img *image.Gray) error`; `printer.Config` gồm địa chỉ, khổ giấy (80 mm là 576 điểm, 58 mm là 384 điểm), tự in sau khi thu tiền.

- [ ] **Step 1: Test hóa đơn:** so với ảnh mẫu cho đơn có dấu tiếng Việt, tên dài, nhiều tùy chọn, chuyển khoản demo, ở hai khổ giấy; bản in lại có chữ "IN LẠI"; có QR đến trang hóa đơn khi có `public_url`, không có thì bỏ hẳn phần QR.
- [ ] **Step 2: Test máy in** với máy in giả lập TCP: giải mã `GS v 0` ra đúng ảnh đã gửi; từ chối kết nối, treo giữa chừng, hết 10 giây thì báo lỗi tiếng Việt; lỗi in không đổi đơn và có nút "In lại".
- [ ] **Step 3: Test màn Cài đặt:** quản lý sửa thông tin quán; mọi người dùng máy này chỉnh được máy in và "In thử"; xem trước hóa đơn; hỏi khi có nội dung chưa lưu.
- [ ] **Step 4: Viết code cho đến khi PASS.**
- [ ] **Step 5: Commit** `feat(desktop): add receipts, printing and settings`

### Task 9: Tra cứu đơn

**Files:**
- Create: `desktop/internal/screens/orders/`
- Test: `desktop/internal/screens/orders/orders_test.go`

**Interfaces:**
- Consumes: `receipt.Render`, `printer.Print`, `pay.Open`, `Session.OnChange("orders", …)`.
- Produces: `orders.View(api backend.API, session *backend.Session, p printer.Store) func()`.

- [ ] **Step 1: Test tra cứu:** mặc định là hôm nay theo giờ Việt Nam; lọc ngày, mã (`42` tìm ra `042`), trạng thái; tải thêm trang; đơn mới từ máy khác tự hiện mà không mất chỗ đang xem.
- [ ] **Step 2: Test chi tiết:** món, tùy chọn, người thu; in lại không tạo đơn; hiện QR trang hóa đơn; đơn chờ thanh toán thì thu tiếp hoặc hủy có lý do; đơn đã thanh toán thì không có nút hủy hay sửa, với cả quản lý.
- [ ] **Step 3: Viết code cho đến khi PASS.**
- [ ] **Step 4: Commit** `feat(desktop): add order lookup`

### Task 10: Ca làm việc trên server

**Files:**
- Create: `server/internal/shift/`, `server/internal/httpapi/shift.go`
- Test: test cùng tên

**Interfaces:**
- Consumes: `idempotency.Do`, bảng `payments`.
- Produces: `shift.NewService(pool)` với `Current`, `Open`, `AddMovement`, `Count`, `Close`, `List`.

- [ ] **Step 1: Viết test:** đầu ca 500.000, thu 120.000 tiền mặt, thu khác 50.000, chi khác 30.000 thì đáng có 640.000; chuyển khoản demo không tính; `TestExpectedHiddenBeforeCount` đọc JSON của mọi API về ca khi ca đang `OPEN`; đếm lại giữ đủ các lần; chênh lệch mà không ghi chú thì `note_required`; còn đơn chờ thì `shift_has_pending_orders`; hai máy cùng mở ca chỉ một thành công; ca qua nửa đêm vẫn là một ca; mở, đếm, chốt đều có nhật ký.
- [ ] **Step 2: Viết code cho đến khi PASS.**
- [ ] **Step 3: Commit** `feat(server): add shifts and cash counts`

### Task 11: Màn hình ca làm việc

**Files:**
- Create: `desktop/internal/screens/shift/`
- Modify: `desktop/internal/app/app.go`
- Test: `desktop/internal/screens/shift/shift_test.go`

**Interfaces:**
- Produces: `shift.View(api backend.API, session *backend.Session) func()`; quản lý thấy thêm lịch sử ca.

- [ ] **Step 1: Viết test:** mở ca; thêm thu, chi khác; đếm theo mệnh giá hoặc nhập tổng; trước khi gửi số đếm, màn hình nói "Bắt đầu đếm là ngừng bán" và không hiện số đáng có; sau đó hiện chênh lệch bằng chữ "Thiếu 20.000đ", không chỉ bằng màu; đếm lại; chốt kèm ghi chú; mất trả lời thì gửi lại cùng khóa; tắt mở app khi đang đếm thì tiếp tục đúng chỗ.
- [ ] **Step 2: Viết code cho đến khi PASS.**
- [ ] **Step 3: Commit** `feat(desktop): add shift screen`

### Task 12: Nghiệm thu bước 2

**Files:**
- Modify: `desktop/internal/e2e/`, `docs/runbooks/`, `AGENTS.md`
- Create: `docs/acceptance/buoc-2.md`

- [ ] **Step 1: Viết `TestSales`** với server thật qua Caddy, dùng một proxy cắt được câu trả lời: mở ca; bán tiền mặt; bán chuyển khoản demo; lưu chờ rồi lấy lại; mất trả lời khi thu tiền rồi mở lại app và gửi lại; đơn hiện ở máy thứ hai; barista báo hết hàng thì máy thu ngân thấy ngay; gọi thẳng API để hủy đơn đã trả bị từ chối; mở trang hóa đơn; máy in giả lập nhận đúng số bản in. Chốt ca với két thiếu 20.000đ. Cuối cùng cộng tiền trong database và đối chiếu từng đồng.
- [ ] **Step 2: Chạy 10 lần liên tiếp** không lỗi, và thêm vào job `e2e`.
- [ ] **Step 3: Diễn tập triển khai:** nâng server từ bản của bước 1 lên khi đang có đơn, rồi quay lại bản trước.
- [ ] **Step 4: Viết `buoc-2.md`** như bước 1, gồm mục "Tự thử trong 10 phút" và phần chưa kiểm tra được: máy in nhiệt thật, màn cảm ứng thật.
- [ ] **Step 5: Commit** `test: add sales acceptance`

## Việc của chủ dự án

| Khi nào | Cần gì |
|---|---|
| Trước Task 6 | Quán dùng Windows hay Mac, có màn hình cảm ứng không |
| Trước Task 8 | Có máy in nhiệt LAN chưa, khổ 58 hay 80 mm |
| Khi nghiệm thu | Bấm thử theo `buoc-2.md`, in thử một hóa đơn |

## Phần chuyển sang bước sau

- Bước 2B, ngay sau bước này, có kế hoạch riêng: app cài máy chủ tại quán, HTTPS trong LAN, sao lưu, khôi phục, cập nhật.
- Bước 3: tem dán ly, hàng chờ pha chế, trạng thái từng món, giao đồ, pager. Đến lúc đó đơn dừng ở `PAID`.
- Bước 4: chọn thành viên khi bán; UC-03: quản lý tạo chương trình, cấp mã vào tài khoản khách, thu ngân quét QR để giảm giá.
- Bước 5: báo cáo doanh thu (tách thanh toán demo) và màn hình xem nhật ký.
- Chưa xếp lịch: nhận chuyển khoản thật, khi chủ dự án chọn được ngân hàng hoặc cổng thanh toán.
