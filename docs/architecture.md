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
        business/           use case và cổng mà use case cần
        repository/         cổng được viết bằng PostgreSQL
      shift/  menu/  staff/  settings/  auth/  receipt/  audit/
    transport/httpapi/      đổi HTTP thành lời gọi use case và ngược lại
    platform/               kỹ thuật dùng chung: database, cấu hình, sự kiện, chống trùng
```

| Lớp | Được import | Không được import |
|---|---|---|
| `model` | thư viện chuẩn, `model` của module khác, `apierr` | `business`, `repository`, `pgx`, `net/http` |
| `business` | `model`, cổng của chính nó, `business` của module khác qua interface | `repository`, `pgx`, `net/http`, `transport` |
| `repository` | `model`, `platform`, `pgx` | `transport`, `net/http` |
| `transport` | `model`, `business` | `repository`, `pgx` |
| `cmd` | tất cả | |

- **Cổng** là interface do `business` khai báo, chỉ có những việc use case cần, đặt tên theo nghiệp vụ (`LockOpenShift`, không phải `SelectShiftForShare`). Yêu cầu về khóa và thứ tự khóa ghi trong chú thích của cổng.
- **Transaction** thuộc về `business`, vì chỉ use case biết những bước nào phải cùng xong. `business` gọi một cổng chạy hàm trong transaction và không thấy `pgx.Tx`. Chống trùng, nhật ký và sự kiện chạy trong cùng transaction đó.
- **Lỗi nghiệp vụ** có mã, thông báo và trường. Mã HTTP được chọn ở `transport`.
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
- `model/` không import React, `api/`, `components/`; kiểu từ API thì `import type`. `components/` nhận dữ liệu qua props, không gọi API. Riêng nội dung ảnh món do `platform/ProductImage` tự tải, vì chỉ nó biết ảnh nào sắp được nhìn thấy; thành phần đưa cho nó mã ảnh.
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

Linter chặn import sai chiều: `depguard` cho Go, `no-restricted-imports` cho React, khai báo trong `desktop/frontend/oxlint.config.ts`. Linter được bật cùng lần chuyển đổi đầu tiên của mỗi phần.

Không làm: lớp trung gian chỉ gọi tiếp, interface không phải cổng mà chỉ có một bản viết, ba kiểu dữ liệu giống hệt nhau cho ba lớp, thư mục trống để dành, hay container tiêm phụ thuộc.

## Đang chuyển đổi

Code có trước tài liệu này chưa theo khung trên. Server chuyển từng module, mỗi lần một PR. Giao diện đã chuyển xong cùng lúc viết lại Menu và Nhân viên, trừ `sales/cart`: phần này có `index.ts` nhưng chưa chia lớp. Việc chuyển không đổi hành vi; test cũ được chuyển chỗ nhưng không nới điều chúng kiểm tra. Tính năng mới viết theo khung này ngay.
