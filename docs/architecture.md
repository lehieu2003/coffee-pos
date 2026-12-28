# Kiến trúc

Dự án theo clean architecture. Quy tắc duy nhất không có ngoại lệ: **phụ thuộc chỉ đi từ ngoài vào trong**. Quy tắc bán hàng không biết đến HTTP, PostgreSQL, React hay MyGo, nên đổi những thứ đó không phải sửa quy tắc bán hàng, và ngược lại.

Chia theo tính năng trước, theo lớp sau. Mọi thứ về đơn hàng nằm cạnh nhau, không rải ra các thư mục `models/`, `services/`, `repositories/` chung.

## Server (Go)

```
server/
  cmd/coffee-server/     ghép các phần lại với nhau
  internal/
    order/               nghiệp vụ: thực thể, quy tắc, use case, cổng
    order/orderpg/       cổng được viết bằng PostgreSQL
    shift/ shift/shiftpg/  menu/ menu/menupg/  ...
    httpapi/             đổi HTTP thành lời gọi use case và ngược lại
```

| Lớp | Ở đâu | Làm gì | Không được import |
|---|---|---|---|
| Nghiệp vụ | `internal/<tính năng>/` | Thực thể, tính tiền, trạng thái hợp lệ, thứ tự các bước, mã lỗi | `pgx`, `net/http`, `httpapi`, package `*pg` |
| Lưu trữ | `internal/<tính năng>/<tính năng>pg/` | SQL, khóa dòng, đổi dòng thành thực thể | `net/http`, `httpapi` |
| Giao tiếp | `internal/httpapi/` | Đọc yêu cầu, gọi use case, đổi kết quả và mã lỗi thành HTTP | `pgx`, package `*pg` |
| Ghép | `cmd/coffee-server/` | Tạo từng phần và nối chúng | |

- **Cổng** là interface do lớp nghiệp vụ khai báo, chỉ có những việc use case cần, đặt tên theo nghiệp vụ (`LockOpenShift`, không phải `SelectShiftForShare`). Yêu cầu về khóa và thứ tự khóa ghi trong chú thích của cổng.
- **Transaction** thuộc về use case, vì chỉ use case biết những bước nào phải cùng xong. Lớp nghiệp vụ nhận một cổng chạy hàm trong transaction và không thấy `pgx.Tx`. Chống trùng, nhật ký và sự kiện chạy trong cùng transaction đó.
- **Lỗi nghiệp vụ** có mã, thông báo và trường. Mã HTTP được chọn ở `httpapi`.
- **Test:** quy tắc thuần test không cần database. Mọi thứ liên quan đến transaction, khóa và đồng thời vẫn test với PostgreSQL thật; không thay bằng bản giả.

## App máy bán (Go)

`internal/bridge` là lớp trong: phiên, gửi yêu cầu, file. Nó không biết MyGo. `internal/window` là lớp ngoài, gắn nó vào cửa sổ. Máy in và những thứ của hệ điều hành cũng là cổng khai báo ở lớp trong.

## Giao diện (React)

```
desktop/frontend/src/
  screens/<id>/
    screen.tsx     ghép các phần của màn
    model/         quy tắc và phép tính thuần
    data/          truy vấn và việc ghi, đổi dữ liệu API sang kiểu của màn
    ui/            thành phần chỉ của màn này
  lib/             dùng chung, không có JSX: giỏ hàng, phiên, gọi API, định dạng
  components/      thành phần dùng chung, không biết nghiệp vụ
```

- `model/` không import React, `lib/api` hay `ui/`; chỉ được import kiểu (`import type`). `data/` không import `ui/`. `ui/` nhận dữ liệu qua props, không gọi API.
- `components/` không import `screens/` và không gọi API.
- Màn này không import màn khác. Dùng chung thì đưa vào `lib/` hoặc `components/`.
- Màn nhỏ thì mỗi phần là một file (`model.ts`, `data.ts`) thay cho thư mục.

## Giữ quy tắc

Linter chặn import sai chiều: `depguard` cho Go, `no-restricted-imports` cho React. Linter được bật cùng lần chuyển đổi đầu tiên của mỗi phần.

Không làm: lớp trung gian chỉ gọi tiếp, interface không phải cổng mà chỉ có một bản viết, ba kiểu dữ liệu giống hệt nhau cho ba lớp, hay container tiêm phụ thuộc. Ghép bằng code thường trong `main.go`.

## Đang chuyển đổi

Package trên server hiện để SQL và nghiệp vụ chung một chỗ. Chuyển từng tính năng, mỗi lần một PR, không đổi hành vi; test cũ được chuyển chỗ nhưng không nới điều chúng kiểm tra. Tính năng mới viết theo khung này ngay.
