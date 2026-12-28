# Thiết kế Coffee POS

Ngày: 2026-12-26. Trạng thái: **đã duyệt**. Sửa ngày 2026-12-27 theo quyết định của chủ dự án: không hoàn tiền; giảm giá chỉ qua mã QR trong tài khoản khách; chuyển khoản là bản demo; server chuyển từ VPS về quán; thêm chốt ca, lưu chờ, chọn món nhanh, tem dán ly; giao diện desktop làm bằng React trong MyGo thay cho UI native.
Yêu cầu gốc: [`docs/use-cases.pdf`](../../use-cases.pdf) (UC-01 đến UC-26).

Quy ước: **[Bạn chốt]** là điều chủ dự án đã nói hoặc có trong PDF. **[Đề xuất]** là lựa chọn của người thiết kế, có thể đổi.

## 1. Mục đích

Hệ thống cho quán cafe bán tại quầy: khách gọi món, trả tiền, nhận pager ESP32, đến lấy đồ khi pager báo rồi trả thiết bị. Nhân viên dùng app desktop để bán hàng và pha chế. Chủ quán dùng cùng app để quản lý. Khách thành viên tích điểm và đổi thưởng.

**Mục tiêu**
- [Bạn chốt] Làm đủ 26 use case, không dừng ở MVP.
- [Bạn chốt] App desktop dùng MyGo.
- [Bạn chốt] Server đặt tại quán, theo hướng của dự án [open-pos](https://github.com/Mirai3103/open-pos). Chỉ học ý tưởng, không chép code vì repo đó không có giấy phép.
- [Bạn chốt] Giữ thành viên, điểm, mã giảm giá QR và pager ESP32.
- [Bạn chốt] Làm như dự án thật, có CI/CD đầy đủ (mục 12).

**Ngoài phạm vi**
- [Bạn chốt] Chọn bàn, quản lý bàn.
- [Bạn chốt] Hoàn tiền. Đơn đã thanh toán thì không hoàn và không hủy; nhân viên làm sai thì tự chịu, ngoài hệ thống. Vì vậy phần hoàn tiền của UC-06 không làm.
- [Bạn chốt] Nhận chuyển khoản thật. Hiện chỉ làm bản demo, chưa liên hệ ngân hàng hay cổng thanh toán.
- [Đề xuất] Nhiều chi nhánh, khách đặt món qua app, giao hàng, tự đối soát ngân hàng, hóa đơn điện tử gửi cơ quan thuế. Chủ quán cần hỏi kế toán về hóa đơn điện tử trước khi bán thật.

**Không được xảy ra**
- Thu tiền một lần nhưng ghi hai lần, hoặc cộng/trừ điểm trùng.
- Báo pager khi chưa đủ món, hoặc báo nhầm pager.
- Màn hình cho thấy đã lưu trong khi server chưa nhận.

## 2. Các cách đã cân nhắc

| Cách | Ưu | Nhược |
|---|---|---|
| **A. Server tại quán, app khách đi qua đường hầm (đã chọn ngày 2026-12-27)** | Mất Internet vẫn bán, pha chế và báo pager được; không thuê VPS; một database | Phải có một máy bật trong giờ bán; máy đó tắt thì app khách và xem từ xa cũng ngừng |
| B. Tất cả trên VPS (chọn lúc đầu, đã bỏ) | Dễ triển khai, xem từ xa dễ | Mất Internet là ngừng bán, pager không báo |
| C. Hai nơi, tự đồng bộ | Chịu lỗi tốt nhất | Phức tạp, dễ lệch điểm và voucher |

**Giảm rủi ro của cách A**
- Máy chủ hỏng là rủi ro lớn nhất. Sao lưu tự động ra nơi thứ hai (USB hoặc cloud) và có cách khôi phục lên máy khác trong 30 phút, được diễn tập.
- Nên có bộ lưu điện cho máy chủ và router. Máy chủ nối dây mạng, không dùng Wi-Fi.
- Máy bán mất kết nối LAN thì giữ giỏ hàng, khóa nút thanh toán và hiện trạng thái. Mỗi thao tác ghi có khóa chống trùng.
- Màn pha chế giữ danh sách đơn tải gần nhất để barista làm tiếp.

## 3. Kiến trúc

```text
                          TẠI QUÁN (mạng LAN, không cần Internet)
Desktop MyGo (thu ngân, pha chế, giao đồ, quản lý) ── HTTPS + SSE ─┐
Pager ESP32 ─────────────────────────────────────── MQTT qua TLS ─┤
                                                                   ▼
              Máy chủ quán: Coffee POS Server (Go API + broker MQTT) → PostgreSQL
                                          ▲
                              cổng lọc, chỉ cho phần khách
                                          ▲
                                  Cloudflare Tunnel
══════════════════════════════════ Internet ═══════════════════════
App khách Flutter, trang hóa đơn ─────────┘
```

**Máy chủ quán**
- [Đề xuất] Một app cài đặt riêng làm bằng MyGo và React: tự cài PostgreSQL 18 và server, tạo quản lý đầu tiên, bật, tắt, xem trạng thái, sao lưu, khôi phục, cập nhật, bật đường hầm. Chủ quán không phải gõ lệnh.
- PostgreSQL và server chạy nền cùng hệ điều hành, không cần ai đăng nhập Windows. PostgreSQL chỉ nghe trên chính máy đó.
- [Đề xuất] Broker MQTT nằm trong server Go, không phải cài thêm Mosquitto.
- Máy chủ có thể dùng chung với máy thu ngân.
- Máy bán kết nối bằng HTTPS với chứng chỉ do server tự tạo. Lần đầu ghép máy, app hiện mã xác nhận để so với mã trên máy chủ, sau đó chỉ tin đúng chứng chỉ ấy. Mật khẩu không bao giờ đi qua LAN dưới dạng đọc được.
- Đường hầm mặc định tắt. Khi bật chỉ mở `/r/*` và API của khách; API nhân viên trả 404. Đường hầm lỗi không ảnh hưởng bán hàng.

| Thư mục | Nội dung |
|---|---|
| `api/` | `openapi.yaml`, nguồn chuẩn của API, và Go client dùng chung |
| `server/` | Go REST API, migration, tác vụ định kỳ |
| `desktop/` | App MyGo native UI |
| `firmware/` | Firmware ESP32 (PlatformIO, Arduino framework) |
| `customer/` | App khách Flutter |
| `tools/pager-sim/` | Pager giả lập nói cùng giao thức MQTT |
| `launcher/` | App cài đặt và quản lý máy chủ quán |
| `deploy/` | Môi trường chạy thử trên máy phát triển và CI. Script cho VPS của bước 1 giữ lại đến khi `launcher/` thay thế xong rồi xóa |
| `.github/` | Workflow CI/CD, Dependabot, mẫu PR |

**Lựa chọn kỹ thuật**
- [Bạn chốt] Go REST API, PostgreSQL, MQTT, ESP32, app khách Flutter (theo PDF). MyGo thay Flutter ở desktop.
- [Bạn chốt] Giao diện desktop làm bằng React, chạy trong cửa sổ MyGo (khóa ở `v1.0.0-beta.16`). Áp dụng cho cả app cài máy chủ.
- [Đề xuất] React 19, TypeScript, Vite, Tailwind 4, Radix qua shadcn/ui, TanStack Query và Router; kiểu dữ liệu API sinh từ `openapi.yaml`; quản lý gói bằng pnpm.
- [Đề xuất] React gọi API qua một scheme riêng do phần Go phục vụ. Go gắn token rồi chuyển tiếp đến server, nên token nằm trong kho bí mật của hệ điều hành và JavaScript không đọc được. In, file trên máy và SSE cũng do Go làm.
- [Đề xuất] Server dùng `net/http`, `pgx`, migration bằng SQL. Chưa dùng Redis.
- [Đề xuất] Server đẩy thay đổi đơn và pager đến desktop bằng SSE. Khi kết nối lại, app tải lại toàn bộ trạng thái.
- Desktop, app khách và firmware không truy cập database. Desktop không nói chuyện trực tiếp với MQTT.

## 4. Vai trò và quyền

| Quyền | Thu ngân | Barista | Giao đồ | Quản lý |
|---|---|---|---|---|
| Tạo đơn, thanh toán, in lại, cấp pager, mở và chốt ca | ✓ | | | ✓ |
| Xem lịch sử ca | | | | ✓ |
| Đăng ký và nhận diện thành viên | ✓ | | | ✓ |
| Cập nhật món pha chế, tắt/mở món hết hàng | | ✓ | | ✓ |
| Báo lại pager, giao đồ, thu pager | ✓ | | ✓ | ✓ |
| Hủy đơn chưa thanh toán | ✓ | | | ✓ |
| Chỉnh điểm, menu, kho, nhân viên, chương trình, báo cáo | | | | ✓ |

Một nhân viên có thể có nhiều vai trò. Server kiểm tra quyền ở mọi API; ẩn nút trên giao diện không thay cho việc này. Khóa tài khoản làm phiên đăng nhập mất hiệu lực ngay. Tài khoản quản lý đầu tiên được tạo trong app cài đặt máy chủ. Không thể khóa quản lý cuối cùng.

## 5. Màn hình desktop

```text
┌ Thu ngân ──────────────────────────────────────────────┐
│ [Tìm món]  Cà phê | Trà | Đá xay | Bánh   ● Đã kết nối │
│ ┌────────┐ ┌────────┐ ┌────────┐ │ Đơn mới              │
│ │ Bạc xỉu│ │ Latte  │ │ Đen đá │ │ 1 Latte L, 50% đường │
│ │ 35.000 │ │ 45.000 │ │ 25.000 │ │   + Trân châu 55.000 │
│ └────────┘ └────────┘ └────────┘ │ Thành viên: Lan, 120đ│
│                                  │ Giảm giá     -5.000  │
│                                  │ Tổng         50.000  │
│                                  │ [Tiền mặt] [CK demo] │
└────────────────────────────────────────────────────────┘
```

- **Thu ngân:** bán hàng, thanh toán, lưu chờ, tra cứu đơn, mở và chốt ca, thành viên.
- [Đề xuất] Chọn món nhanh: ô món hiện số lượng đã chọn và mã tắt từ chữ đầu, như `CPSD` cho Cà phê sữa đá; tìm được bằng mã tắt; có phím tắt cho tìm món và thu tiền.
- Mỗi món có thể có một ảnh minh họa, không bắt buộc. Quản lý thêm, đổi, bỏ trong màn Menu; thu ngân thấy ở ô món, và app khách sẽ dùng lại. Ảnh nằm trong database nên có trong bản sao lưu; server chỉ giữ bản đã thu nhỏ và mã hóa lại, không giữ file gốc hay vị trí GPS.
- **Pha chế:** đơn theo thứ tự thanh toán, tùy chọn từng món, bấm để chuyển trạng thái món.
- **Giao đồ:** đơn đã sẵn sàng, trạng thái pager, báo lại, giao đồ, thu pager.
- **Quản lý:** báo cáo, menu, kho, nhân viên, chương trình, khách hàng, pager, nhật ký, cài đặt.

Giao diện tiếng Việt, nút đủ lớn cho màn hình cảm ứng, dùng được ở 1280×800.

## 6. Quy tắc nghiệp vụ

### 6.1 Đơn hàng
```text
PENDING_PAYMENT → PAID → PREPARING → READY → COMPLETED
       └──→ CANCELLED
```
- Món: `QUEUED → MAKING → DONE`. Món đầu tiên sang `MAKING` thì đơn sang `PREPARING`. Tất cả món `DONE` thì đơn sang `READY`.
- `COMPLETED` cần đã giao đủ món và pager đã thu, hoặc được đánh dấu mất, hoặc đơn không có pager.
- Trạng thái thanh toán riêng: `UNPAID`, `PAID`. Chỉ hủy được đơn chưa thanh toán.
- Mã đơn ngắn theo ngày, như `042`, dùng để gọi khách; mã nội bộ là duy nhất vĩnh viễn. Ngày tính theo giờ Việt Nam.
- Tên món, giá, tùy chọn và giảm giá được chép vào đơn khi tạo. Sau khi thanh toán, không sửa được món.
- Server luôn tự tính tiền; số tiền từ app chỉ để đối chiếu. Tiền là số nguyên VND.

### 6.2 Thanh toán, hóa đơn
- Mỗi đơn trả đủ bằng một phương thức: tiền mặt hoặc chuyển khoản.
- Tiền mặt: nhập số khách đưa, app hiện tiền thừa.
- [Bạn chốt] Chuyển khoản là bản demo: màn hình hiện một QR minh họa ghi rõ "DEMO", thu ngân bấm xác nhận để đi tiếp. QR không phải mã ngân hàng, nên không ai chuyển nhầm tiền thật được. Thanh toán demo được đánh dấu riêng trong dữ liệu và trên hóa đơn. Mỗi môi trường bật tắt riêng, mặc định tắt.
- Ghi thanh toán, dùng voucher và cộng điểm nằm trong một transaction.
- In qua máy in nhiệt mạng LAN bằng ESC/POS, gửi dạng ảnh để đúng dấu tiếng Việt. In lỗi không ảnh hưởng đơn, có nút in lại.
- Gửi hóa đơn: hiện QR dẫn đến trang hóa đơn có mã ngẫu nhiên, không chứa số điện thoại hay email của khách.
- [Bạn chốt] Không có hoàn tiền. Trước khi thu, app cho xem lại đơn và tổng tiền, vì thu rồi thì không sửa được.

### 6.3 Ưu đãi và mã giảm giá
- [Bạn chốt] Giảm giá chỉ được áp dụng khi khách đưa mã QR giảm giá trong tài khoản của họ và thu ngân quét mã đó. App không tự giảm và không tự gợi ý.
- Quản lý tạo chương trình: giảm theo phần trăm hoặc số tiền, có thời hạn, đơn tối thiểu, mức giảm tối đa và nhóm món áp dụng. Từ chương trình, mã được cấp vào tài khoản khách, do quản lý tặng hoặc do khách đổi điểm.
- Mỗi mã thuộc một khách và dùng một lần. Khi quét, server kiểm tra chủ mã, thời hạn, điều kiện và trạng thái.
- [Đề xuất] Mỗi đơn dùng tối đa một mã, nên không có cộng dồn. Tổng không dưới 0.
- Mã: `AVAILABLE → RESERVED` khi gắn vào đơn chờ thanh toán, `USED` khi thanh toán xong. Hủy đơn chưa thanh toán thì trả về `AVAILABLE`, hoặc `EXPIRED` nếu đã quá hạn.

### 6.4 Thành viên và điểm
- Khách có mã thành viên và QR. Tra được bằng QR, mã hoặc số điện thoại; thu ngân thấy tên và số điện thoại che bớt để xác nhận.
- Tài khoản xác minh bằng mã gửi qua email. Nhân viên có thể tạo tài khoản tại quầy; tài khoản tích điểm được ngay nhưng phải xác minh mới được đổi thưởng.
- Điểm = phần nguyên của (tiền sau giảm giá ÷ tỷ lệ), nhân hệ số hạng rồi làm tròn xuống. Mặc định 10.000đ = 1 điểm, cấu hình được.
- Sổ điểm chỉ ghi thêm: `EARN`, `REDEEM`, `ADJUSTMENT`, `EXPIRE`. Mỗi sự kiện có khóa duy nhất.
- Điểm có thể có hạn; dùng điểm sắp hết hạn trước.
- Đổi thưởng không bao giờ được làm số dư âm.
- Đổi thưởng trừ điểm, trừ tồn phần thưởng và tạo voucher trong một transaction.
- Hạng tính theo chi tiêu 12 tháng gần nhất. Mức và hệ số do quản lý cấu hình.
- Quản lý chỉnh điểm phải nhập lý do.

### 6.5 Kho
- Có nguyên liệu, đơn vị, phiếu nhập, kiểm kê và định mức cho từng size, topping.
- Trừ kho khi món chuyển sang `MAKING`. Tồn âm vẫn cho bán nhưng phải cảnh báo, vì số liệu kho có thể lệch thực tế.
- Cảnh báo khi dưới ngưỡng. Quản lý hoặc barista tắt món hết hàng thủ công.

### 6.6 Ca làm việc
- [Bạn chốt] Có mở ca, chốt ca và đếm két, để biết ca nào thiếu tiền và ai chịu trách nhiệm.
- [Đề xuất] Quán có một két, nên mỗi lúc chỉ một ca mở. Mở ca nhập tiền đầu ca. Phải có ca đang mở mới thu tiền được.
- Tiền đáng có = tiền đầu ca + tiền mặt đã thu + thu khác − chi khác. Thu, chi khác phải có lý do. Chuyển khoản demo không tính vào két.
- Chốt ca: thu ngân nhập số tiền đếm được trước, sau đó app mới hiện số đáng có và chênh lệch. Đếm lại được, nhưng mọi lần đếm đều được lưu. Có chênh lệch thì phải ghi chú.
- Bắt đầu đếm thì ngừng thu tiền và không quay lại bán được. Còn đơn chờ thanh toán thì chưa đếm được. Ca đã chốt không sửa.

### 6.7 Tem dán ly
[Đề xuất] Khi đơn đã thanh toán, in mỗi ly một tem 50×30 mm gồm mã đơn, tên món, size, tùy chọn, ghi chú. Cần máy in tem riêng; tắt được. Làm ở bước 3.

### 6.8 Nhật ký
Ghi người thực hiện, thời điểm, trước và sau, lý do cho: hủy đơn, chỉnh điểm, giá, nhân viên, chương trình, kho, pager bị mất. Không có API sửa hoặc xóa nhật ký.

## 7. Pager

Trạng thái: `IDLE`, `ASSIGNED`, `NOTIFYING`, `RETURN_PENDING`, `MAINTENANCE`, `LOST`. Online/offline lưu riêng.
Ràng buộc duy nhất trong database bảo đảm một pager chỉ thuộc một đơn đang hoạt động, và ngược lại.

| Topic | Chiều | Nội dung |
|---|---|---|
| `pagers/{id}/cmd` | server → pager | `command_id`, `ALERT` hoặc `RESET`, `expires_in` |
| `pagers/{id}/ack` | pager → server | `command_id`, kết quả |
| `pagers/{id}/status` | pager → server | online, pin nếu có, phiên bản firmware; giữ lại, có Last Will |

- QoS 1. Lệnh không được broker giữ lại. Pager bỏ qua `command_id` đã xử lý nhưng vẫn gửi lại ACK.
- Khi đơn `READY`, server gửi `ALERT`. Không có ACK sau 5 giây thì gửi lại, tối đa 3 lần, rồi hiện "Chưa xác nhận, hãy gọi mã 042".
- Pager kết nối lại khi đơn vẫn `READY` thì server gửi lệnh mới. ACK chỉ nghĩa là pager đã nhận, không phải khách đã lấy đồ.
- Khi thu pager, server gửi `RESET`; có ACK mới về `IDLE`. Không có ACK thì vào `RETURN_PENDING`, nhân viên thử lại hoặc chuyển bảo trì.
- Lệnh cần gửi được lưu cùng transaction đổi trạng thái đơn, nên server khởi động lại không làm mất.
- Mỗi pager có tài khoản MQTT riêng và chỉ truy cập topic của mình.
- Phần cứng: ESP32, LED, còi, motor rung qua transistor, đo pin tùy chọn. Chân cắm nằm trong một file cấu hình. Wi-Fi nhập qua trang cấu hình phát từ thiết bị.
- Không còn pager rảnh thì đơn vẫn tiếp tục và nhân viên gọi mã.

## 8. Dữ liệu

Dùng các bảng gợi ý trong PDF, thêm: `user_roles`, `sessions`, `categories`, `promotions`, `tiers`, `loyalty_lots`, `ingredients`, `recipes`, `stock_movements`, `pager_commands`, `idempotency_keys`, `settings`.

- `orders.customer_id` có thể null.
- Khóa duy nhất cho điểm: loại sự kiện + mã sự kiện nguồn.
- Đổi thưởng và dùng voucher khóa dòng tài khoản hoặc voucher trước khi kiểm tra.
- Món, nhân viên và khách đã có giao dịch chỉ được ngừng dùng, không xóa.

## 9. API, lỗi và bảo mật

- API dưới `/v1`. Mọi thao tác ghi về đơn, tiền, điểm, kho và pager cần header `Idempotency-Key`. Cùng khóa nhưng khác nội dung thì bị từ chối.
- Lỗi có mã ổn định và thông báo tiếng Việt. Khi hết thời gian chờ, app gửi lại bằng cùng khóa, không tạo thao tác mới.
- Mật khẩu băm Argon2id. Token phiên lưu ở server dưới dạng băm, ở desktop trong kho bí mật của hệ điều hành. Giới hạn số lần đăng nhập và xin mã xác minh.
- Máy chủ quán chỉ mở cổng HTTPS và MQTT TLS trong LAN. Không mở cổng nào trên router. PostgreSQL chỉ nghe trên máy chủ.
- Wi-Fi của khách phải tách khỏi mạng của máy bán.
- API của khách và nhân viên dùng loại phiên riêng. Khách chỉ đọc được dữ liệu của mình.
- Bí mật tạo lúc cài, nằm trong file chỉ tài khoản dịch vụ đọc được, không đưa vào Git.
- Sao lưu database mỗi ngày, trước mỗi lần cập nhật và khi bấm nút; mã hóa, giữ 30 ngày, có bản ở nơi thứ hai. Thiếu nơi thứ hai hoặc sao lưu lỗi thì app cảnh báo quản lý.

## 10. App khách

Đăng ký, xác minh email, đăng nhập, QR thành viên, số dư, lịch sử, hạn điểm, hạng, phần thưởng, đổi thưởng và mã giảm giá. Không đặt món hay thanh toán.

App khách đi qua đường hầm nên cần máy chủ quán đang bật và có Internet. App giữ QR thành viên và các mã giảm giá đã tải để khách vẫn mở được khi không kết nối được; mã chỉ được kiểm tra và trừ khi thu ngân quét.

## 11. Báo cáo

Theo khoảng ngày: doanh thu gộp, giảm giá, doanh thu thuần, số đơn, món bán chạy, phương thức thanh toán, điểm đã cộng/đổi/hết hạn, sử dụng pager, tỷ lệ báo thất bại, tồn kho. Xuất CSV. Thanh toán demo được tách riêng, không cộng vào doanh thu.

## 12. CI/CD và vận hành

[Bạn chốt] Repo GitHub công khai `lehieu2003/coffee-pos`, một repo cho mọi phần. Nhánh `main` luôn triển khai được; mọi thay đổi qua PR và phải qua CI.

**CI trên mỗi PR.** Chỉ chạy phần bị ảnh hưởng; thay đổi `api/` chạy tất cả. Một job tổng luôn chạy và là điều kiện để merge.

| Phần | Kiểm tra |
|---|---|
| API | Lint OpenAPI, phát hiện thay đổi phá vỡ, code sinh ra phải khớp với file đã commit |
| Server | Format, `go vet`, lint, test với race detector, test tích hợp với PostgreSQL thật và broker MQTT trong server, chạy migration từ database trống và từ bản trước |
| Desktop | `go vet`, kiểm tra kiểu và lint TypeScript, test giao diện bằng Vitest, test toàn luồng bằng Playwright, build macOS, Windows, Linux |
| Firmware | Build PlatformIO, test logic giao thức trên máy tính |
| App khách | Format, analyze, test, build Android |
| Toàn hệ thống | Mua hàng, pha chế, báo pager giả lập, thu pager, cộng điểm |
| Bảo mật | `govulncheck`, quét bí mật, quét image; Dependabot cập nhật thư viện |

**CD**

| Đích | Kích hoạt | Cách làm |
|---|---|---|
| Bản thử | Merge vào `main` | Build server cho Windows, macOS, Linux và image; quét lỗ hổng |
| Server và app máy chủ | Tag `server-v*` | Build bộ cài, ký bản cập nhật, chạy thử cài mới và nâng cấp, duyệt rồi công bố trên GitHub Releases |
| Desktop | Tag `desktop-v*` | Build bộ cài, ký bản cập nhật, chạy thử, duyệt rồi công bố bản nháp trên GitHub Releases |
| Firmware | Tag `firmware-v*` | Đính kèm file `.bin` và checksum vào GitHub Release; nạp qua USB |
| App khách | Tag `customer-v*` | Build AAB đã ký; tải lên kênh thử nghiệm khi có tài khoản cửa hàng |

- App máy chủ tải bản mới, kiểm tra chữ ký, sao lưu, cập nhật rồi kiểm tra sức khỏe. Thất bại thì tự quay lại bản trước. Chủ quán bấm cập nhật; app không tự cập nhật trong giờ bán.
- Migration phải tương thích với bản server liền trước, nên quay lại không cần đảo database. Việc xóa cột làm ở bản phát hành sau.
- Server báo phiên bản desktop tối thiểu. App cũ hơn được yêu cầu cập nhật; không tự khởi động lại khi đang có đơn.
- Bản cập nhật desktop phát hành qua GitHub Releases, dùng cơ chế cập nhật có chữ ký của MyGo với `tagPrefix` là `desktop-v`.
- Action bên thứ ba được khóa theo commit SHA. Bí mật nằm trong GitHub Environments.
- Giám sát: log JSON có mã yêu cầu, `/healthz`, `/readyz`; app máy chủ hiện và báo khi server, database, MQTT, sao lưu, ổ đĩa hoặc đường hầm có vấn đề.
- Có tài liệu vận hành: cài máy chủ, thêm máy bán, cập nhật, quay lại, khôi phục lên máy khác, thay pager.

**Cần chủ dự án cung cấp trước lần phát hành thật:** máy chủ tại quán, nơi lưu bản sao lưu thứ hai, tên miền và tài khoản Cloudflare cho app khách, dịch vụ gửi email. Chứng chỉ ký macOS/Windows và tài khoản cửa hàng ứng dụng là tùy chọn; chưa có thì app vẫn build được nhưng hệ điều hành sẽ cảnh báo khi cài.

## 13. Thứ tự làm

| Bước | Kết quả | Use case |
|---|---|---|
| 1. Nền tảng | Repo, CI, API, database, đăng nhập, menu, nhân viên, khung desktop | 01, 22, 24 |
| 2. Bán hàng | Đơn, thanh toán, hóa đơn, hủy đơn chưa trả, tra cứu, lưu chờ, ca làm việc | 02, 04–07 |
| 2B. Máy chủ tại quán | App cài đặt, HTTPS trong LAN, sao lưu, khôi phục, cập nhật | |
| 3. Pha chế và pager | Hàng chờ, MQTT, giả lập, firmware, giao và thu, tem dán ly | 08–13 |
| 4. Thành viên | Tài khoản, điểm, thưởng, mã giảm giá, hạng, chương trình | 03, 14–21, 25 |
| 5. Quản lý | Kho, báo cáo | 23, 26 |
| 6. App khách và phát hành | Flutter, đường hầm, bộ cài, diễn tập khôi phục | 14, 17–20 |

Mỗi bước có kế hoạch riêng và chạy được trước khi sang bước sau. Giảm giá làm ở bước 4 vì cần tài khoản khách; khách tự mở mã trên điện thoại khi có app khách ở bước 6. Trong một bước, chốt `openapi.yaml` và migration trước, sau đó server, desktop và firmware mới làm song song.

## 14. Nghiệm thu

- Mua vãng lai từ đầu đến cuối, không có bước chọn bàn.
- Gửi cùng yêu cầu thanh toán nhiều lần, kể cả đồng thời, chỉ tạo một thanh toán và một lần cộng điểm.
- Đơn 85.000đ của khách có 120 điểm cho kết quả 128 điểm (hệ số hạng 1).
- Hai yêu cầu đổi thưởng đồng thời không làm vượt số dư hoặc tồn phần thưởng.
- Hai đơn không nhận được cùng một pager.
- Còn một món chưa xong thì không có lệnh `ALERT`. Pager offline thì hiện yêu cầu gọi mã.
- Server khởi động lại giữa lúc báo vẫn gửi tiếp lệnh.
- Không có đường nào hủy hay hoàn đơn đã thanh toán, kể cả gọi thẳng API.
- Rút dây Internet của quán: vẫn bán, pha chế, báo pager và chốt ca được.
- Khôi phục bản sao lưu lên một máy khác, các máy bán nối lại và số liệu khớp.
- Tổng tiền các đơn tiền mặt trong ca khớp với số đáng có khi chốt ca.
- Một mã giảm giá quét ở hai máy cùng lúc chỉ dùng được cho một đơn.
- Thu ngân gọi thẳng API quản lý bị từ chối.
- Mất mạng khi thanh toán không tạo đơn hoặc thanh toán trùng.
- Khôi phục được database từ bản sao lưu.
- PR có test lỗi không merge được. Merge vào `main` tự build bộ cài thử của máy chủ.
- Triển khai một bản lỗi có chủ đích thì hệ thống tự quay lại bản trước.
- App desktop bản cũ tự cập nhật được lên bản mới đã ký.

Test tự động dùng PostgreSQL thật trong Docker và broker MQTT thật của server, giao diện dùng Vitest và Playwright. Máy in và ESP32 thật cần kiểm tra thủ công.

## 15. Để người xây tự quyết

Tên hàm, cấu trúc package, bố cục chi tiết, màu sắc, thư viện nhỏ và nội dung thông báo, miễn không trái các quy tắc trên.
