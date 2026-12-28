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
- Ở server, mã 503 `unavailable` nghĩa là chắc chắn chưa ghi (trừ đăng xuất, gửi lại vô hại). Mọi transaction có ghi đi qua `db.InTx`: lỗi lúc commit mà chưa rõ kết quả thành `db.ErrCommitUnclear` và ra 500 `internal`. Không bắt lỗi này rồi đổi sang mã khác.
- Món và nhân viên chỉ ngừng dùng, không xóa. Nhật ký chỉ ghi thêm.
- Giao diện tiếng Việt, dùng được ở 1280×800 và 1024×720, sáng và tối, vùng bấm cao tối thiểu 44.
- Task đụng đến giao diện phải nạp skill `ui-ux-pro-max`, đọc `design-system/coffee-pos/MASTER.md` trước khi viết code, và đi hết mục 8 của file đó trước khi mở PR. Màu, cỡ chữ, khoảng cách và thành phần lấy từ `desktop/frontend/src/styles.css` và `src/shared/ui/`.
- Test server dùng PostgreSQL thật qua testcontainers, không mock database.
- Code sinh ra được commit và không sửa tay.
- Bước 1 chưa có `Idempotency-Key`, SSE và Mosquitto; chúng vào bước 2 và 3.
- Việc ghi làm đổi menu, đơn, ca hay thông tin quán thì gọi `events.Notify(ctx, tx, events.<Topic>)` trong chính transaction đó, và chỉ khi dữ liệu thật sự đổi.

## Tổ chức code

Dự án theo **clean architecture**: đọc `docs/architecture.md` trước khi viết code. Phụ thuộc chỉ đi từ ngoài vào trong, và không dồn code vào một file.

- Chia theo trách nhiệm: mỗi file một việc, tên file nói được việc đó. File code quá khoảng 300 dòng hoặc làm hai việc thì tách. File test chia theo hành vi, quá khoảng 500 dòng thì tách.
- React: `features/<tính năng>/`, hoặc một phần con như `features/sales/checkout/`, có `screen.tsx` để ghép, `model` cho quy tắc thuần, `api` cho truy vấn và việc ghi, `components` cho thành phần. Phần dùng chung nằm ở `platform/` và `shared/`.
- Go: `modules/<tính năng>/` có `model`, `business`, `repository`. `business` không import `pgx` hay `net/http`; `transport` chỉ đổi HTTP sang use case.
- Không lặp code giữa các package. Cũng không tạo lớp trừu tượng hay thư mục chưa ai dùng.

## Giao diện React

App mở giao diện React trong `desktop/frontend/`. Phần Go cho nó là `desktop/internal/bridge` (phiên, chuyển tiếp API, file cục bộ) và `desktop/internal/window` (cửa sổ MyGo).

- **Thêm màn:** tạo `src/features/<id>/screen.tsx` export mặc định một `Screen`; `features/staff` là mẫu nhỏ nhất đủ các phần. App tự tìm thấy, nên không sửa file chung nào. `order` lấy theo bảng ở mục 5 của `MASTER.md`.
- **Token chỉ ở phía Go.** Không đưa token vào kết quả hàm bind, sự kiện, lỗi hay log. Chỉ cửa sổ của app được gọi hàm bind. Thêm hàm hoặc kiểu ở Go thì chạy `make generate`.
- **Gọi API** chỉ trong `api/` của tính năng, bằng `await ok(api.GET("/v1/...", { signal }))`; lỗi luôn là `ApiError`. `screen.tsx` gọi hook truy vấn rồi đưa dữ liệu và các việc ghi xuống thành phần qua props. Không dùng `fetch` thẳng.
- Yêu cầu nhận 401 `unauthenticated` tự chờ đăng nhập lại rồi được gửi lại với đúng nội dung và header cũ, một lần cho mỗi lần đăng nhập. Quá giờ, đứt mạng và lỗi khác không tự gửi lại, vì server có thể đã ghi. Không bật `retry` cho việc ghi. Người khác đăng nhập thì cả app được dựng lại và kết quả cũ bị bỏ, nên màn hình phải đọc lại từ server mỗi khi mở.
- Việc ghi bị lỗi thì hỏi `isUnclear(err)`: true là server có thể đã ghi, kể cả khi nhận 503, nên màn hình nói "chưa rõ" và đọc lại từ server.
- 403 `forbidden`: app tự đọc lại quyền, đóng màn không còn được dùng và báo người dùng. Màn hình không tự xử lý, và không hẹn tải lại khi `isForbidden(err)`.
- Ảnh món hiện bằng `ProductImage` của `platform/`; thành phần chỉ đưa mã ảnh. Phần Go giữ ảnh trong thư mục dữ liệu của app, và chỉ đường dẫn `/v1/product-images/{id}` được trả thứ không phải JSON.
- Trường được gửi cả danh sách mà không có `version`, như vai trò, thì đọc lại trong cùng `mutationFn` rồi chỉ áp phần người dùng đã đổi. Đọc lỗi thì không ghi.
- Dữ liệu có thể đổi từ máy khác thì gọi `useChanges({ menu: menuKeys.all })` của `platform/changes` trong `api/` của tính năng, với giá trị là phần đầu `queryKey` cần đọc lại. Hook tự lo lúc đứt mạng, hết phiên và truy vấn đang ẩn; nhân viên chưa có topic. Form giữ nội dung đang gõ trong state riêng, không chép lại từ truy vấn. Test giả lời báo bằng `host.change(["orders"])`.
- Hẹn tải lại bằng `refetchInterval` của `useQuery`, không dùng `setInterval`: trong lúc hết phiên, các lần gọi theo nhịp cố định dồn lại rồi cùng gửi đi.
- Chỉ mở hộp thoại từ thao tác của người dùng hoặc từ kết quả của một lời gọi API, không từ timer, để không gì nằm trên hộp đăng nhập lại.
- Màn hình có nội dung chưa lưu thì gọi `useUnsaved(dirty && "Bỏ thay đổi của …?")`, và gọi hàm nó trả về trước khi tự bỏ nội dung đó. Đổi màn, đăng xuất, đóng cửa sổ và thoát app tự hỏi. Hết phiên hoặc đổi người dùng thì không hỏi.
- Tải lại trang làm mất nội dung chưa lưu mà không hỏi, nên chỉ `mygo dev` tải lại được. Không thêm mục menu hay phím tải lại.
- Mỗi máy chỉ chạy một bản app, vì hai bản sẽ ghi đè file của nhau.
- `<button>` tự viết thì gọi `ignoreHeld` và `takeFocus` như `Button`; WebKit không tự đưa focus vào nút được bấm.
- Không dùng script, font hay ảnh từ Internet, và không dùng `dangerouslySetInnerHTML`. Không nới CSP trong `vite.config.ts`.
- `src/architecture.test.ts` chạy linter trên các file cố ý viết sai để chứng minh từng luật import và độ dài. Đổi luật trong `oxlint.config.ts` thì thêm ca vào đó.
- Test màn hình dựng bằng `renderScreen()`, vốn tự chạy axe, và trả lời API bằng MSW. jsdom không đo được màu và bố cục, nên `frontend/e2e/` kiểm tra chúng trong Chromium và WebKit với server thật.
- `desktop/internal/webhost` chạy giao diện trong trình duyệt để test. App không được import nó.
- Gói npm khóa đúng phiên bản, càng ít càng tốt. Không gói nào được chạy script lúc cài. `mygo-runtime` phải cùng bản với MyGo.

## Lệnh

| Lệnh | Việc |
|---|---|
| `make generate` | Sinh lại code, gồm kiểu TypeScript của API và của hàm bind |
| `make lint` | golangci-lint, gồm cả định dạng `gofumpt`; `tsc`, oxlint và prettier |
| `make test` | Test `api`, `server` với `-race`; test `desktop` và `mygo vet`; Vitest |
| `make build` | Build ra `server/bin/` và `desktop/build/` |
| `make e2e` | Playwright: giao diện trong Chromium và WebKit với server thật trong Docker; không nằm trong `make check`. Chạy một phần: `make e2e ARGS="foundation --project webkit"` |
| `make test-window` | Giao diện trong cửa sổ thật của hệ điều hành; không nằm trong `make check` |
| `make check` | Cả bốn và test bộ lọc của CI; báo lỗi nếu `generate` làm thay đổi file |

Cần Node 22.22.2 trở lên và pnpm. Sửa giao diện và xem ngay: `make install-frontend` một lần, rồi `go tool mygo dev` trong `desktop/`.

Thêm `MODULES=server` để chỉ chạy một phần; phần React là `MODULES=frontend`. `make build VERSION=1.2.3` gán phiên bản cho server.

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
