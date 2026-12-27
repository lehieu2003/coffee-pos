# Coffee POS

Thiết kế: `docs/superpowers/specs/`. Kế hoạch từng bước: `docs/superpowers/plans/`.

## Quy tắc chung

- Module: `github.com/lehieu2003/coffee-pos/{api,server,desktop}`; `server` và `desktop` dùng `replace` đến `../api`.
- `CGO_ENABLED=0` khi build. Riêng `go test -race` được bật cgo.
- MyGo khóa ở `v1.0.0-beta.16`. Trong `desktop/`, đọc tài liệu đúng bản tại `$(go list -m -f '{{.Dir}}' github.com/egoist/mygo)/docs`, **không** đọc bản MyGo khác vì có thể mới hơn. Trước khi viết UI, chạy `go tool mygo skills get maintenance`.
- Tiền là số nguyên VND (`int64`). Giờ lưu UTC, hiển thị `Asia/Ho_Chi_Minh`.
- API dưới `/v1`; lỗi có mã ổn định và thông báo tiếng Việt.
- Server kiểm tra quyền ở mọi API. Bí mật không vào Git và không vào log.
- **Repo công khai:** không ghi IP, tên miền thật, email cá nhân hay đường dẫn máy cá nhân vào file, commit hoặc PR.
- Món và nhân viên chỉ ngừng dùng, không xóa. Nhật ký chỉ ghi thêm.
- Giao diện tiếng Việt, dùng được ở 1280×800, vùng bấm cao tối thiểu 44.
- Task đụng đến giao diện phải nạp skill `ui-ux-pro-max`, đọc `design-system/coffee-pos/MASTER.md` trước khi viết code, và đi hết mục 8 của file đó trước khi mở PR. Màu, cỡ chữ, khoảng cách và thành phần lấy từ package `look`.
- Màn hình desktop gọi API bằng `backend.Run`, và chỉ mở hộp thoại từ handler hoặc từ `done` của `Run`. Trong lúc phiên hết hạn, `Run` giữ mọi kết quả, nên `ErrUnauthenticated` không đến màn hình và không hộp thoại nào nằm trên hộp đăng nhập lại. Mở hộp thoại từ timer, `ui.Watch` hoặc goroutine riêng thì phá quy tắc này. `backend.RunContext` chỉ dành cho màn đăng nhập.
- `call` của `Run` chỉ chạy một lần và phải truyền `ctx` nó nhận được cho mọi yêu cầu. Yêu cầu nào nhận 401 `unauthenticated` thì tự chờ đăng nhập lại rồi gửi lại chính nó với đúng nội dung cũ, một lần cho mỗi lần đăng nhập; yêu cầu đã xong không bị gửi lại. Quá giờ, đứt mạng và mọi lỗi khác không tự gửi lại, vì server có thể đã ghi. Người khác đăng nhập, đăng xuất hoặc đóng màn thì `done` không chạy dù server có thể đã ghi, nên màn hình phải tải lại từ server mỗi khi mở.
- Sau một việc ghi bị lỗi, hỏi `backend.Unclear(err)`: true là server có thể đã ghi (mất trả lời, 502, 504, mã `internal`), nên màn hình nói "chưa rõ" và đọc lại từ server.
- Ở server, mã 503 `unavailable` nghĩa là chắc chắn chưa ghi (trừ đăng xuất, gửi lại vô hại). Mọi transaction có ghi đi qua `db.InTx`: lỗi lúc commit mà chưa rõ kết quả thành `db.ErrCommitUnclear` và ra 500 `internal`. Không bắt lỗi này rồi đổi sang mã khác.
- Yêu cầu nào nhận 403 `forbidden` thì `Session` tự đọc lại quyền, và `shell` đóng màn không còn được dùng rồi báo người dùng. Màn hình không tự xử lý, và không hẹn tải lại khi `backend.Forbidden(err)`.
- Trường được gửi cả danh sách mà không có `version`, như vai trò, thì đọc lại trong cùng `call` rồi chỉ áp phần người dùng đã đổi. Đọc lỗi thì không ghi.
- Việc hẹn giờ phải chờ `done` của lần trước rồi mới hẹn lần sau, và phải hủy trong `ui.OnCleanup`. Hẹn theo nhịp cố định thì các lần gọi lúc hết phiên dồn lại và cùng gửi đi sau khi đăng nhập.
- Màn hình có nội dung chưa lưu thì gọi `unsaved.Declare` một lần khi dựng view, và gọi `unsaved.Ask` trước khi tự bỏ nội dung đó. `shell` hỏi khi đổi màn và đăng xuất, `main` hỏi khi đóng cửa sổ và thoát app. Hết phiên hoặc đổi người dùng thì không hỏi. Test có hộp hỏi thì dựng màn trong `shell.View`.
- Mọi test màn hình gọi `uitest.Check`. Hàng hoặc thẻ có `OnClick` phải gọi thêm `Focusable()`.
- Test server dùng PostgreSQL thật qua testcontainers, không mock database.
- Code sinh ra được commit và không sửa tay.
- Bước 1 chưa có `Idempotency-Key`, SSE và Mosquitto; chúng vào bước 2 và 3.

## Lệnh

| Lệnh | Việc |
|---|---|
| `make generate` | Sinh lại code |
| `make lint` | golangci-lint, gồm cả định dạng `gofumpt` |
| `make test` | Test `api`, `server` với `-race`; test `desktop` và `mygo vet` |
| `make build` | Build ra `server/bin/` và `desktop/build/` |
| `make e2e` | Test nghiệm thu: app thật với server thật trong Docker; không nằm trong `make check` |
| `make check` | Cả bốn và test bộ lọc của CI; báo lỗi nếu `generate` làm thay đổi file |

Thêm `MODULES=server` để chỉ chạy một phần. `make build VERSION=1.2.3` gán phiên bản cho server.

## Nhánh và PR

- `main` luôn triển khai được. Mọi thay đổi đi qua PR, không đẩy thẳng lên `main`.
- Viết test trước và thấy test FAIL rồi mới viết code.
- Chạy `make check` trước khi đẩy. Chỉ merge khi `ci-ok` xanh và PR đã được review.
- Commit theo Conventional Commits, như `feat(server): add menu management`.
- Mỗi PR chỉ sửa file thuộc task của mình. Cần đổi `api/openapi.yaml` hoặc migration đã merge thì hỏi người điều phối trước.
- GitHub Action khóa theo commit SHA, ghi phiên bản trong chú thích.

## Triển khai và bảo mật

- `deploy/` chạy trên VPS và **không** được CD cập nhật: sửa xong phải chép lại bằng tay, xem `docs/runbooks/staging-setup.md`. Đầu ra của `deploy.sh` hiện trong log công khai, nên không in bí mật, IP hay tên miền.
- `staging.yml` có quyền ghi và bí mật, nên chỉ chạy sau khi CI của một push vào `main` thành công. Không dùng `pull_request_target`, không checkout code của PR trong workflow này.
- Logic của workflow nằm trong `.github/scripts/` và có test: `.github/scripts/staging_test.sh`, `.github/scripts/security_test.sh`.
- Lỗ hổng chưa sửa được ngay thì ghi vào `.github/vuln-ignore.txt` kèm hạn tối đa 90 ngày và lý do. gitleaks báo nhầm thì thêm đúng Fingerprint vào `.gitleaksignore`.
