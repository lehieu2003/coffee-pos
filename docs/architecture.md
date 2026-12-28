# Kiến trúc

Dự án theo clean architecture. Quy tắc duy nhất không có ngoại lệ: **phụ thuộc chỉ đi từ ngoài vào trong**. Quy tắc bán hàng không biết đến HTTP, PostgreSQL, React hay MyGo.

Chia theo tính năng trước, theo lớp sau. Mọi thứ về đơn hàng nằm cạnh nhau.

## Server (Go)

```
server/
  cmd/coffee-server/        đọc cấu hình, tạo từng phần và nối chúng
  internal/
    modules/
      order/
        model/              thực thể, kiểu dữ liệu vào ra, quy tắc thuần như tính tiền
        business/           use case (service.go) và cổng mà use case cần (ports.go)
        repository/         cổng được viết bằng PostgreSQL
      shift/  menu/  staff/  settings/  auth/  receipt/  audit/
    transport/httpapi/      đổi HTTP thành lời gọi use case và ngược lại
    platform/               kỹ thuật dùng chung: database, cấu hình, sự kiện, chống trùng
    work/                   cổng chung của mọi business: transaction, chống trùng, nhật ký, lời báo
    apierr/                 lỗi nghiệp vụ: mã, thông báo, trường
```

| Lớp | Được import | Không được import |
|---|---|---|
| `model` | thư viện chuẩn, `model` của module khác, `apierr` | `business`, `repository`, `pgx`, `net/http` |
| `business` | `model`, `work`, `apierr`, cổng của chính nó, `business` của module khác qua interface | `repository`, `platform`, `pgx`, `net/http`, `transport` |
| `repository` | `model`, `business` để viết cổng của nó, `platform`, `pgx`, `repository` khác khi phải ghi trong cùng transaction | `transport`, `net/http` |
| `transport` | `model`, `business`, `platform` | `repository`, `pgx` |
| `platform` | `work`, `apierr`, `pgx` | mọi module, `transport` |
| `work`, `apierr` | thư viện chuẩn, `uuid` | mọi thứ còn lại |
| `cmd` | tất cả | |

- **Cổng** là interface do `business` khai báo, chỉ có những việc use case cần, đặt tên theo nghiệp vụ (`LockOpenShift`, không phải `SelectShiftForShare`). Yêu cầu về khóa và thứ tự khóa ghi trong chú thích của cổng.
- **Transaction** thuộc về `business`, vì chỉ use case biết những bước nào phải cùng xong. `business` không thấy `pgx.Tx`:
  - Mỗi module khai báo hai cổng. `Store` là nơi lưu, nhúng `work.Runner[Tx]`, hoặc `work.OnceRunner[Tx, R]` khi việc ghi có `Idempotency-Key`. `Tx` nhúng `work.Tx` (`Record` ghi nhật ký, `Notify` báo topic) và thêm những việc đọc, khóa, ghi của module.
  - `Store.InTx` và `Store.Once` đưa `Tx` cho use case. Việc ghi và khóa chỉ có ở `Tx`, nên không gọi được bên ngoài transaction. Thứ tự gọi trong use case là thứ tự khóa.
  - Trong hàm đó chỉ dùng `Tx`, không gọi `Store` hay service khác tự mở transaction: việc ghi ở đó không bị bỏ cùng, và nhiều yêu cầu cùng lúc sẽ giữ hết kết nối rồi chờ nhau. Cần dữ liệu thì thêm việc đọc vào `Tx`.
  - `repository` nhúng `pgwork.Runner` hoặc `pgwork.OnceRunner` và `pgwork.Tx`, nên chỉ viết phần SQL của module. Đọc nhiều truy vấn trong một bản dữ liệu là một hàm của `Store`, không cần cổng riêng.
  - `business` trả nguyên lỗi lạ. Lỗi lúc commit mà chưa rõ kết quả vẫn là `db.ErrCommitUnclear` khi đến `transport`.
- **Lỗi nghiệp vụ** có mã, thông báo và trường. Mã HTTP được chọn ở `transport`, trong bảng của `status.go`.
- **Nối** ở `cmd`: `settingsbiz.NewService(settingsrepo.New(pool))`, rồi đưa vào `httpapi.Services`. `modules/settings` là mẫu nhỏ nhất đủ các phần.
- **Test:** quy tắc thuần test không cần database. Mọi thứ liên quan đến transaction, khóa và đồng thời test với PostgreSQL thật, không thay bằng bản giả.
- Import hai package trùng tên thì đặt tên theo module: `ordermodel`, `orderbiz`, `orderrepo`.

## App máy bán (Go)

`internal/bridge` là lớp trong: phiên, gửi yêu cầu, file. Nó không biết MyGo. `internal/window` là lớp ngoài, gắn nó vào cửa sổ. Máy in và những thứ của hệ điều hành cũng là cổng khai báo ở lớp trong.

## Giao diện (React)

```
desktop/frontend/src/
  app/                      khởi động, khung app, danh sách màn
  features/<tính năng>/
    screen.tsx              đọc truy vấn, chọn trạng thái, ghép các phần
    model/                  quy tắc và phép tính thuần
    api/                    khóa truy vấn, truy vấn, việc ghi, đổi dữ liệu API sang kiểu của tính năng
    components/             thành phần của tính năng này
    index.ts                chỉ khi tính năng khác cần dùng
  platform/                 gọi API, phiên, sự kiện, file, TanStack Query
  shared/                   ui, format, hooks dùng ở nhiều tính năng, không biết nghiệp vụ
```

- `app` import được `features`, `platform`, `shared`. `features` import được `platform`, `shared`, và tính năng khác **chỉ qua `index.ts`** của nó, không vòng. `platform` và `shared` không import `features` hay `app`; `shared` không import `platform`.
- `model/` không import React, `api/`, `components/`; kiểu từ API thì `import type`. `components/` nhận dữ liệu qua props, không gọi API.
- Khóa truy vấn khai báo một chỗ trong `api/queryKeys.ts` của tính năng, đi từ rộng đến hẹp. Không viết mảng khóa trong component.
- Đang tải, trống, lỗi và có nội dung được suy ra từ truy vấn ở mỗi lần vẽ, không chép vào state.
- Mỗi file component một component, tên file trùng tên component. File tối đa 300 dòng, component tối đa 200, một khối JSX tối đa 80. Không viết hàm `renderX()`, hãy tạo component.
- Tính năng nhỏ thì `model` và `api` là một file thay cho thư mục.
- Tính năng lớn được có **phần con**: thư mục nằm cạnh `screen.tsx`, làm trọn một việc riêng, như `sales/cart` và `sales/checkout`. Mỗi phần con có `index.ts` và theo cùng các lớp `model/`, `api/`, `components/`.
  - Phần còn lại của tính năng và các phần con khác chỉ dùng nó qua `index.ts`, bằng đường tương đối: `./cart` từ `screen.tsx`, `../cart` từ `sales/components/`, `../../cart` từ `sales/checkout/components/`.
  - Phần con không dùng `screen.tsx` hay các lớp của tính năng chứa nó. Các phần con không vòng nhau.
  - Tính năng khác không thấy phần con; cần dùng thì `features/sales/index.ts` xuất ra.
- `model/` chỉ lấy kiểu từ `platform`, `shared/hooks`, phần con và tính năng khác, vì `index.ts` của chúng kéo theo React và API.
- File không thuộc `app`, `features/<tên>`, `platform` hay `shared` thì không import được gì của app.

## Giữ quy tắc

Linter chặn import sai chiều:

- Go: `.golangci.yml`. `depguard` lo các luật theo phần đầu đường dẫn; `revive` lo cặp lớp của các module, như `modules/<tên>/repository`, vì `depguard` không viết được. Luật theo thư mục, nên module mới tự có luật. `.github/scripts/layers_test.sh` chạy linter trên các import cố ý sai; đổi luật thì thêm ca vào đó.
- React: `no-restricted-imports`, khai báo trong `desktop/frontend/oxlint.config.ts`.

Không làm: lớp trung gian chỉ gọi tiếp, interface không phải cổng mà chỉ có một bản viết, ba kiểu dữ liệu giống hệt nhau cho ba lớp, thư mục trống để dành, hay container tiêm phụ thuộc.

## Đang chuyển đổi

Code có trước tài liệu này chưa theo khung trên. Server chuyển từng module, mỗi lần một PR; đã xong `settings`, và `auth` nên đi trước `order` và `shift` vì hai module này cần biết người đang đăng nhập. Khi chuyển `auth`: id người thao tác và mã yêu cầu được đặt vào và đọc ra từ `ctx` ở `work`, phần ghi nhật ký bằng SQL nằm ở `platform`, để `platform` không phải import module nào. Mỗi lần chuyển thì xóa ngoại lệ của module đó trong `.golangci.yml`; chuyển `menu` thì xóa cả `apierr.Error.Status`. Giao diện đã chuyển xong cùng lúc viết lại Menu và Nhân viên, trừ `sales/cart`: phần này có `index.ts` nhưng chưa chia lớp. Việc chuyển không đổi hành vi; test cũ được chuyển chỗ nhưng không nới điều chúng kiểm tra. Tính năng mới viết theo khung này ngay.
