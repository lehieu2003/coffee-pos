# Thiết kế Coffee POS

Ngày: 2026-12-26. Trạng thái: **đã duyệt**. Sửa ngày 2026-12-27 theo quyết định của chủ dự án: không hoàn tiền; giảm giá chỉ qua mã QR trong tài khoản khách; chuyển khoản là bản demo.
Yêu cầu gốc: [`docs/use-cases.pdf`](../../use-cases.pdf) (UC-01 đến UC-26).

Quy ước: **[Bạn chốt]** là điều chủ dự án đã nói hoặc có trong PDF. **[Đề xuất]** là lựa chọn của người thiết kế, có thể đổi.

## 1. Mục đích

Hệ thống cho quán cafe bán tại quầy: khách gọi món, trả tiền, nhận pager ESP32, đến lấy đồ khi pager báo rồi trả thiết bị. Nhân viên dùng app desktop để bán hàng và pha chế. Chủ quán dùng cùng app để quản lý. Khách thành viên tích điểm và đổi thưởng.

**Mục tiêu**
- [Bạn chốt] Làm đủ 26 use case, không dừng ở MVP.
- [Bạn chốt] App desktop dùng MyGo.
- [Bạn chốt] Server đặt trên VPS.
- [Bạn chốt] Làm như dự án thật, có CI/CD đầy đủ (mục 12).

**Ngoài phạm vi**
- [Bạn chốt] Chọn bàn, quản lý bàn.
- [Bạn chốt] Hoàn tiền. Đơn đã thanh toán thì không hoàn và không hủy; nhân viên làm sai thì tự chịu, ngoài hệ thống. Vì vậy phần hoàn tiền của UC-06 không làm.
- [Bạn chốt] Nhận chuyển khoản thật. Hiện chỉ làm bản demo, chưa liên hệ ngân hàng hay cổng thanh toán.
- [Đề xuất] Bán hàng khi mất Internet, nhiều chi nhánh, khách đặt món qua app, giao hàng, tự đối soát ngân hàng, hóa đơn điện tử gửi cơ quan thuế, chốt ca và đếm két.

**Không được xảy ra**
- Thu tiền một lần nhưng ghi hai lần, hoặc cộng/trừ điểm trùng.
- Báo pager khi chưa đủ món, hoặc báo nhầm pager.
- Màn hình cho thấy đã lưu trong khi server chưa nhận.

## 2. Các cách đã cân nhắc

| Cách | Ưu | Nhược |
|---|---|---|
| A. Server tại quán, app khách đi qua VPS | Mất Internet vẫn bán được | Phải có máy luôn bật ở quán |
| **B. Tất cả trên VPS (đã chọn)** | Dễ triển khai, xem từ xa dễ, một database | Mất Internet là ngừng bán, pager không báo |
| C. Hai nơi, tự đồng bộ | Chịu lỗi tốt nhất | Phức tạp, dễ lệch điểm và voucher |

**Giảm rủi ro của cách B**
- Quán nên có 4G dự phòng cho router. Đây là biện pháp chính.
- App luôn hiện trạng thái kết nối. Khi mất mạng, giỏ hàng đang nhập được giữ trên máy, nút thanh toán bị khóa.
- Mỗi thao tác ghi có khóa chống trùng, nên gửi lại sau khi rớt mạng không tạo bản ghi thứ hai.
- Màn pha chế giữ danh sách đơn tải gần nhất để barista làm tiếp và gọi mã đơn bằng miệng.

## 3. Kiến trúc

```text
Desktop MyGo (thu ngân, pha chế, giao đồ, quản lý) ─┐ HTTPS + SSE
App khách Flutter ──────────────────────────────────┤
                                                    ▼
                               VPS: Caddy → Go API → PostgreSQL
                                              │
                                          Mosquitto
                                              ▲ MQTT qua TLS
Pager ESP32 ──────────────────────────────────┘
```

| Thư mục | Nội dung |
|---|---|
| `api/` | `openapi.yaml`, nguồn chuẩn của API, và Go client dùng chung |
| `server/` | Go REST API, migration, tác vụ định kỳ |
| `desktop/` | App MyGo native UI |
| `firmware/` | Firmware ESP32 (PlatformIO, Arduino framework) |
| `customer/` | App khách Flutter |
| `tools/pager-sim/` | Pager giả lập nói cùng giao thức MQTT |
| `deploy/` | Docker Compose, Caddy, Mosquitto, sao lưu, giám sát |
| `.github/` | Workflow CI/CD, Dependabot, mẫu PR |

**Lựa chọn kỹ thuật**
- [Bạn chốt] Go REST API, PostgreSQL, MQTT, ESP32, app khách Flutter (theo PDF). MyGo thay Flutter ở desktop.
- [Đề xuất] MyGo native UI, khóa ở `v1.0.0-beta.16`. Không cần Bun và test được giao diện bằng `go test`.
- [Đề xuất] Server dùng `net/http`, `pgx`, migration bằng SQL. Chưa dùng Redis.
- [Đề xuất] Server đẩy thay đổi đơn và pager đến desktop bằng SSE. Khi kết nối lại, app tải lại toàn bộ trạng thái.
- Desktop, app khách và firmware không truy cập database. Desktop không nói chuyện trực tiếp với MQTT.

## 4. Vai trò và quyền

| Quyền | Thu ngân | Barista | Giao đồ | Quản lý |
|---|---|---|---|---|
| Tạo đơn, thanh toán, in lại, cấp pager | ✓ | | | ✓ |
| Đăng ký và nhận diện thành viên | ✓ | | | ✓ |
| Cập nhật món pha chế, tắt/mở món hết hàng | | ✓ | | ✓ |
| Báo lại pager, giao đồ, thu pager | ✓ | | ✓ | ✓ |
| Hủy đơn chưa thanh toán | ✓ | | | ✓ |
| Chỉnh điểm, menu, kho, nhân viên, chương trình, báo cáo | | | | ✓ |

Một nhân viên có thể có nhiều vai trò. Server kiểm tra quyền ở mọi API; ẩn nút trên giao diện không thay cho việc này. Khóa tài khoản làm phiên đăng nhập mất hiệu lực ngay. Tài khoản quản lý đầu tiên được tạo bằng lệnh trên server. Không thể khóa quản lý cuối cùng.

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

- **Thu ngân:** bán hàng, thanh toán, tra cứu đơn, thành viên.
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

### 6.6 Nhật ký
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
- Chỉ mở cổng HTTPS và MQTT TLS. PostgreSQL không mở ra Internet.
- API của khách và nhân viên dùng loại phiên riêng. Khách chỉ đọc được dữ liệu của mình.
- Bí mật nằm trong biến môi trường, không đưa vào Git.
- Sao lưu database mỗi đêm ra ngoài VPS, giữ 30 ngày, có script khôi phục được chạy thử.

## 10. App khách

Đăng ký, xác minh email, đăng nhập, QR thành viên, số dư, lịch sử, hạn điểm, hạng, phần thưởng, đổi thưởng và voucher. Không đặt món hay thanh toán.

## 11. Báo cáo

Theo khoảng ngày: doanh thu gộp, giảm giá, doanh thu thuần, số đơn, món bán chạy, phương thức thanh toán, điểm đã cộng/đổi/hết hạn, sử dụng pager, tỷ lệ báo thất bại, tồn kho. Xuất CSV. Thanh toán demo được tách riêng, không cộng vào doanh thu.

## 12. CI/CD và vận hành

[Bạn chốt] Repo GitHub công khai `lehieu2003/coffee-pos`, một repo cho mọi phần. Nhánh `main` luôn triển khai được; mọi thay đổi qua PR và phải qua CI.

**CI trên mỗi PR.** Chỉ chạy phần bị ảnh hưởng; thay đổi `api/` chạy tất cả. Một job tổng luôn chạy và là điều kiện để merge.

| Phần | Kiểm tra |
|---|---|
| API | Lint OpenAPI, phát hiện thay đổi phá vỡ, code sinh ra phải khớp với file đã commit |
| Server | Format, `go vet`, lint, test với race detector, test tích hợp với PostgreSQL và Mosquitto thật, chạy migration từ database trống và từ bản trước |
| Desktop | `go vet`, `mygo vet`, test giao diện, build macOS, Windows, Linux |
| Firmware | Build PlatformIO, test logic giao thức trên máy tính |
| App khách | Format, analyze, test, build Android |
| Toàn hệ thống | Mua hàng, pha chế, báo pager giả lập, thu pager, cộng điểm |
| Bảo mật | `govulncheck`, quét bí mật, quét image; Dependabot cập nhật thư viện |

**CD**

| Đích | Kích hoạt | Cách làm |
|---|---|---|
| Staging | Merge vào `main` | Build image amd64 và arm64, đẩy lên GHCR, triển khai, smoke test |
| Production | Tag `server-v*`, cần người duyệt | Dùng đúng image đã qua staging; sao lưu, migration, triển khai, kiểm tra sức khỏe |
| Desktop | Tag `desktop-v*` | Build bộ cài, ký bản cập nhật, thử trên staging, duyệt rồi công bố bản nháp trên GitHub Releases |
| Firmware | Tag `firmware-v*` | Đính kèm file `.bin` và checksum vào GitHub Release; nạp qua USB |
| App khách | Tag `customer-v*` | Build AAB đã ký; tải lên kênh thử nghiệm khi có tài khoản cửa hàng |

- Staging và production có database, tài khoản MQTT, tên miền và bí mật riêng. Hai môi trường có thể chung VPS lúc đầu nhưng giới hạn tài nguyên riêng.
- Triển khai theo digest của image. Kiểm tra sức khỏe thất bại thì tự quay lại image trước.
- Migration phải tương thích với bản server liền trước, nên quay lại không cần đảo database. Việc xóa cột làm ở bản phát hành sau.
- Production không triển khai trong giờ bán hàng, trừ sửa lỗi khẩn cấp.
- Server báo phiên bản desktop tối thiểu. App cũ hơn được yêu cầu cập nhật; không tự khởi động lại khi đang có đơn.
- Bản cập nhật desktop phát hành qua GitHub Releases, dùng cơ chế cập nhật có chữ ký của MyGo với `tagPrefix` là `desktop-v`.
- GitHub Actions dùng khóa SSH chỉ để triển khai, giới hạn lệnh. Action bên thứ ba được khóa theo commit SHA. Bí mật nằm trong GitHub Environments.
- Giám sát: log JSON có mã yêu cầu, `/healthz`, `/readyz`, metrics; cảnh báo khi API, database, MQTT, sao lưu hoặc chứng chỉ có vấn đề. Kiểm tra uptime phải chạy từ ngoài VPS.
- Có tài liệu vận hành: triển khai, quay lại, khôi phục, đổi bí mật, thay pager.

**Cần chủ dự án cung cấp trước lần phát hành thật:** tên miền, quyền SSH vào VPS, dịch vụ gửi email, nơi lưu bản sao lưu. Chứng chỉ ký macOS/Windows và tài khoản cửa hàng ứng dụng là tùy chọn; chưa có thì app vẫn build được nhưng hệ điều hành sẽ cảnh báo khi cài.

## 13. Thứ tự làm

| Bước | Kết quả | Use case |
|---|---|---|
| 1. Nền tảng | Repo, CI, triển khai staging, API, database, đăng nhập, menu, nhân viên, khung desktop | 01, 22, 24 |
| 2. Bán hàng | Đơn, thanh toán, hóa đơn, hủy đơn chưa trả, tra cứu | 02, 04–07 |
| 3. Pha chế và pager | Hàng chờ, MQTT, giả lập, firmware, giao và thu | 08–13 |
| 4. Thành viên | Tài khoản, điểm, thưởng, mã giảm giá, hạng, chương trình | 03, 14–21, 25 |
| 5. Quản lý | Kho, báo cáo | 23, 26 |
| 6. App khách và phát hành | Flutter, production, bộ cài desktop, diễn tập khôi phục | 14, 17–20 |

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
- Một mã giảm giá quét ở hai máy cùng lúc chỉ dùng được cho một đơn.
- Thu ngân gọi thẳng API quản lý bị từ chối.
- Mất mạng khi thanh toán không tạo đơn hoặc thanh toán trùng.
- Khôi phục được database từ bản sao lưu.
- PR có test lỗi không merge được. Merge vào `main` tự lên staging.
- Triển khai một bản lỗi có chủ đích thì hệ thống tự quay lại bản trước.
- App desktop bản cũ tự cập nhật được lên bản mới đã ký.

Test tự động dùng PostgreSQL và Mosquitto thật trong Docker, giao diện dùng bộ test của MyGo. Máy in và ESP32 thật cần kiểm tra thủ công.

## 15. Để người xây tự quyết

Tên hàm, cấu trúc package, bố cục chi tiết, màu sắc, thư viện nhỏ và nội dung thông báo, miễn không trái các quy tắc trên.
