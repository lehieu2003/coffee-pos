# Bước 1: Nền tảng Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Quản lý đăng nhập được vào app desktop, quản lý nhân viên và menu qua API trên staging; mọi thay đổi đi qua CI/CD.

**Architecture:** Một monorepo có ba Go module: `api` (OpenAPI và client sinh ra), `server` (REST API trên PostgreSQL) và `desktop` (MyGo native UI). Desktop chỉ gọi server qua `api/client`. Server đóng gói thành image, chạy bằng Docker Compose sau Caddy.

**Tech Stack:** Go 1.27.5, MyGo v1.0.0-beta.16, PostgreSQL 18, pgx v5.14.0, goose v3.30.2, oapi-codegen v2.9.0, testcontainers-go v0.45.0, golangci-lint v2.16.0, Caddy 2, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-26-coffee-pos-design.md` (mục 3, 4, 5, 6.6, 8, 9, 12, 13; UC-01, UC-22, UC-24)

## Global Constraints

- Module: `github.com/lehieu2003/coffee-pos/{api,server,desktop}`; `server` và `desktop` dùng `replace` đến `../api`.
- `CGO_ENABLED=0` khi build. Riêng `go test -race` được bật cgo.
- MyGo khóa ở `v1.0.0-beta.16`. Đọc tài liệu đúng bản tại `$(go list -m -f '{{.Dir}}' github.com/egoist/mygo)/docs`, **không** đọc checkout `my-go/mygo` vì nó mới hơn. Trước khi viết UI, chạy `go tool mygo skills get maintenance`.
- Tiền là số nguyên VND (`int64`). Giờ lưu UTC, hiển thị `Asia/Ho_Chi_Minh`.
- API dưới `/v1`; lỗi có mã ổn định và thông báo tiếng Việt.
- Server kiểm tra quyền ở mọi API. Bí mật không vào Git và không vào log. **Repo công khai:** không ghi IP, tên miền thật, email cá nhân hay đường dẫn máy cá nhân vào file, commit hoặc PR.
- Món và nhân viên chỉ ngừng dùng, không xóa. Nhật ký chỉ ghi thêm.
- Giao diện tiếng Việt, dùng được ở 1280×800, vùng bấm cao tối thiểu 44.
- Test server dùng PostgreSQL thật qua testcontainers, không mock database.
- Code sinh ra được commit và không sửa tay.
- Bước này chưa có `Idempotency-Key`, SSE và Mosquitto; chúng vào bước 2 và 3, khi có đơn và pager dùng đến.

## Review Focus

1. Tên tiếng Việt gõ ở dạng Unicode tổ hợp và dựng sẵn (`Bạc xỉu`) phải được coi là một, không tạo món trùng → Task 6.
2. Giá nhập `35.000` phải thành 35000, không thành 35; giá âm, có chữ hoặc quá lớn phải báo lỗi tại ô → Task 9.
3. Phiên hết hạn khi đang sửa món: app yêu cầu đăng nhập lại và giữ nội dung đang nhập → Task 9.
4. Hai quản lý sửa cùng một món: người lưu sau được báo xung đột, không ghi đè im lặng → Task 6, 9.
5. Bấm Lưu nhiều lần khi mạng chậm chỉ gửi một yêu cầu → Task 8.

## Cấu trúc file

```text
api/openapi.yaml  api/client/client.gen.go
server/cmd/coffee-server/main.go         lệnh serve, migrate, create-manager
server/internal/config/                  đọc biến môi trường
server/internal/db/  (migrations/*.sql)  kết nối, migration, transaction
server/internal/dbtest/                  database cho test
server/internal/auth/                    mật khẩu, phiên, quyền
server/internal/audit/                   ghi nhật ký
server/internal/staff/  internal/menu/   nghiệp vụ và truy vấn của từng phần
server/internal/httpapi/ (api.gen.go)    HTTP, middleware, đổi lỗi sang JSON
desktop/main.go  desktop/mygo.json
desktop/internal/backend/                bọc api/client, phiên, trạng thái mạng
desktop/internal/screens/{login,shell,staff,menu}/
deploy/  .github/workflows/  Makefile  AGENTS.md
```

## Chia việc cho worker Orca

| Đợt | Task | Ghi chú |
|---|---|---|
| 1 | 1 → 2 → 3 | Một worker, làm tuần tự vì mọi phần khác dựa vào đây |
| 2 | 4, 7, 10 | Song song, ba worktree |
| 3 | 5, 6, 8 | Song song; 8 dùng backend giả nên không chờ 5 |
| 4 | 9, 11 | Song song; 9 cần 7 và 8 đã merge |
| 5 | 12 | Kiểm tra toàn bộ |

Tối đa 3 worker. Mỗi worker chỉ sửa file trong task của mình. Cần đổi `openapi.yaml` hoặc migration đã merge thì hỏi coordinator. Mỗi task được một worker khác review trước khi merge; merge từng nhánh và chạy lại CI.

---

### Task 1: Khung repo và CI

**Files:**
- Create: `Makefile`, `AGENTS.md`, `CLAUDE.md` (một dòng `@AGENTS.md`), `README.md`, `.gitignore`, `.editorconfig`, `.golangci.yml`, `.github/workflows/ci.yml`, `.github/pull_request_template.md`
- Create: `api/go.mod`, `server/go.mod`, `server/cmd/coffee-server/main.go`, `server/internal/version/version.go`, `desktop/` (từ template)
- Test: `server/internal/version/version_test.go`, `desktop/main_test.go`

**Interfaces:**
- Produces: lệnh `make lint`, `make test`, `make build`, `make generate`, `make check` (cả bốn, và báo lỗi nếu `generate` làm thay đổi file); `version.Version string` gán được bằng `-ldflags`, mặc định `"dev"`; job CI tổng tên `ci-ok`.

- [ ] **Step 1: Tạo desktop** bằng `go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.16 init -template native -name "Coffee POS" -module github.com/lehieu2003/coffee-pos/desktop desktop`. Đặt `identifier` là `com.lehieu2003.coffeepos`. Bỏ skill trùng trong `desktop/` vì gốc repo đã có.
- [ ] **Step 2: Viết test** `TestDefaultVersion`: `version.Version == "dev"`. Chạy `cd server && go test ./...`, mong đợi FAIL vì chưa có biến.
- [ ] **Step 3: Tạo `version.go`, lệnh `coffee-server version`** in ra phiên bản. Chạy lại, mong đợi PASS.
- [ ] **Step 4: Viết `Makefile` và `.golangci.yml`** (bật `errcheck`, `govet`, `staticcheck`, `gosec`, `bodyclose`, `sqlclosecheck`, `gofumpt`). `make test` chạy `-race` cho `server` và `api`; với `desktop` chạy `go test ./...` và `go tool mygo vet .`.
- [ ] **Step 5: Viết `ci.yml`** cho `pull_request` và `push` vào `main`, `permissions: contents: read`, hủy lượt cũ của cùng PR. Job `changes` xác định phần bị đổi; `api`, `server`, `desktop` chạy theo đó. Đổi `api/`, `Makefile` hoặc `.github/` thì chạy tất cả. Desktop biên dịch chéo cho `darwin`, `windows`, `linux` × `amd64`, `arm64` trên Ubuntu. `ci-ok` luôn chạy, thất bại khi có job `failure` hoặc `cancelled`, chấp nhận `skipped`. Mọi action khóa theo commit SHA, ghi phiên bản trong chú thích.
- [ ] **Step 6: Viết `AGENTS.md`** gồm Global Constraints ở trên, các lệnh `make` và quy tắc nhánh, PR.
- [ ] **Step 7: Kiểm tra:** `make check` thoát 0; `go run github.com/rhysd/actionlint/cmd/actionlint@latest` không báo lỗi.
- [ ] **Step 8: Commit** `chore: scaffold monorepo and CI`

### Task 2: Hợp đồng API

**Files:**
- Create: `api/openapi.yaml`, `api/client/client.gen.go`, `api/oapi-client.yaml`, `server/internal/httpapi/api.gen.go`, `server/oapi-server.yaml`
- Modify: `Makefile`, `.github/workflows/ci.yml`
- Test: `api/openapi_test.go`

**Interfaces:**
- Produces: package `client` với `ClientWithResponses`; `httpapi.StrictServerInterface` dùng `net/http`. Các operation sau, đúng `operationId`:

| operationId | Đường dẫn | Quyền |
|---|---|---|
| `getMeta` | `GET /v1/meta` → `version`, `min_desktop_version` | công khai |
| `login` | `POST /v1/auth/login` `username`, `password` → `token`, `expires_at`, `staff` | công khai |
| `logout` | `POST /v1/auth/logout` | đăng nhập |
| `getMe`, `changeMyPassword` | `GET /v1/me`, `POST /v1/me/password` | đăng nhập |
| `listStaff`, `createStaff` | `GET`, `POST /v1/staff` | `staff.manage` |
| `updateStaff`, `resetStaffPassword` | `PATCH /v1/staff/{id}`, `POST /v1/staff/{id}/password` | `staff.manage` |
| `getMenu` | `GET /v1/menu?include_inactive=` → `categories`, `products`, `modifier_groups` | `menu.read` |
| `createCategory`, `updateCategory` | `POST /v1/categories`, `PUT /v1/categories/{id}` | `menu.manage` |
| `createProduct`, `updateProduct` | `POST /v1/products`, `PUT /v1/products/{id}` | `menu.manage` |
| `createModifierGroup`, `updateModifierGroup` | `POST /v1/modifier-groups`, `PUT /v1/modifier-groups/{id}` | `menu.manage` |
| `setProductAvailability`, `setModifierAvailability` | `PATCH /v1/products/{id}/availability`, `PATCH /v1/modifiers/{id}/availability` `sold_out` | `menu.availability` |

Schema chính:
- `Staff`: `id`, `username`, `display_name`, `roles[]` (`cashier`, `barista`, `server`, `manager`), `permissions[]`, `active`.
- `Category`: `id`, `name`, `position`, `active`, `version`.
- `Product`: `id`, `category_id`, `name`, `description`, `position`, `active`, `sold_out`, `version`, `variants[]` (`id`, `name`, `price`, `position`, `active`), `modifier_group_ids[]`.
- `ModifierGroup`: `id`, `name`, `min_select`, `max_select`, `active`, `version`, `modifiers[]` (`id`, `name`, `price`, `position`, `active`, `sold_out`). Đường, đá và topping đều là nhóm; mức đường là nhóm có min = max = 1.
- `Error`: `code`, `message`, `field?`, `request_id`. Mã: `invalid_request`, `unauthenticated`, `invalid_credentials`, `too_many_attempts`, `forbidden`, `not_found`, `duplicate_name`, `version_conflict`, `last_manager`, `internal`, `payload_too_large`, `not_implemented`, `unavailable`.
- Giá: `int64`, 0 đến 100.000.000. Tên: 1–100 ký tự.

- [ ] **Step 1: Viết test** `TestSpecIsValid` (kin-openapi `Validate`) và `TestOperations`: tập `operationId` đúng bằng bảng trên; mọi operation không công khai đều khai báo `bearerAuth` và phản hồi 401, 403.
- [ ] **Step 2: Chạy** `cd api && go test ./...`, mong đợi FAIL vì thiếu file.
- [ ] **Step 3: Viết `openapi.yaml`**, cấu hình oapi-codegen và nối vào `make generate`. Chạy lại test, mong đợi PASS.
- [ ] **Step 4: Thêm vào CI** `oasdiff breaking` so với `main`. Bỏ qua khi `main` chưa có file; chỉ cho qua khi PR có nhãn `api-breaking`.
- [ ] **Step 5: Kiểm tra** `make check` thoát 0, chạy `make generate` lần hai không đổi file.
- [ ] **Step 6: Commit** `feat(api): define auth, staff and menu contract`

### Task 3: Database

**Files:**
- Create: `server/internal/config/config.go`, `server/internal/db/db.go`, `server/internal/db/migrations/00001_init.sql`, `server/internal/dbtest/dbtest.go`
- Modify: `server/cmd/coffee-server/main.go`
- Test: `server/internal/db/db_test.go`, `server/internal/config/config_test.go`

**Interfaces:**
- Produces:
  - `config.Load(getenv func(string) string) (Config, error)`; biến `DATABASE_URL` (bắt buộc), `LISTEN_ADDR` (`:8080`), `TRUSTED_PROXIES` (danh sách CIDR), `MIN_DESKTOP_VERSION` (`0.1.0`), `LOG_LEVEL` (`info`).
  - `db.Open(ctx, url string) (*pgxpool.Pool, error)`, `db.Migrate(ctx, url string) error`, `db.InTx(ctx, pool *pgxpool.Pool, fn func(pgx.Tx) error) error`.
  - `dbtest.New(t *testing.T) *pgxpool.Pool`: một container cho cả package, mỗi test một database đã migrate, chạy song song được.
  - Lệnh `coffee-server migrate`.

Bảng: `users`, `roles`, `user_roles`, `sessions`, `login_attempts`, `categories`, `products`, `product_variants`, `modifier_groups`, `modifiers`, `product_modifier_groups`, `audit_logs`. ID là UUID, mặc định `uuidv7()`. `roles` có sẵn 4 vai trò. Ràng buộc: giá trong khoảng của Task 2; `0 <= min_select <= max_select`; `version` bắt đầu từ 1; `users.username` duy nhất ở dạng thường; `name_key` duy nhất trong danh mục (với món), trong món (với size), trong nhóm (với tùy chọn), toàn bảng (với danh mục và nhóm). `product_modifier_groups` có `position` để giữ thứ tự nhóm của món. `audit_logs`: `actor_id`, `action`, `entity_type`, `entity_id`, `before`, `after` (jsonb), `reason`, `request_id`, `created_at`; trigger chặn `UPDATE` và `DELETE`.

- [ ] **Step 1: Viết test** `TestMigrateFromEmpty` (chạy hai lần không lỗi, có 4 vai trò), `TestAuditIsAppendOnly` (`UPDATE` và `DELETE` đều lỗi), `TestNegativePriceRejected`, `TestInTxRollsBack` (hàm trả lỗi thì không có dòng nào), `TestLoadRequiresDatabaseURL`.
- [ ] **Step 2: Chạy** `cd server && go test ./internal/db ./internal/config`, mong đợi FAIL.
- [ ] **Step 3: Viết migration và các hàm trên.** goose nhúng file bằng `embed`, dùng khóa của PostgreSQL để hai tiến trình không migrate cùng lúc.
- [ ] **Step 4: Chạy lại**, mong đợi PASS với `-race`.
- [ ] **Step 5: Thêm CI** kiểm tra nâng cấp: migrate bằng code của `main`, rồi bằng code của PR. Để chắc chắn quay lại bản trước được, trên schema mới chạy tiếp `migrate` của `main`, test `./internal/...` của `main` với migration của PR, và `coffee-server serve` của `main` với `/readyz` phải trả 200. `/readyz` chỉ ping database, nên việc xóa cột bản cũ đang dùng do bước test phát hiện. Mỗi phần bỏ qua khi `main` chưa có lệnh `migrate` hoặc `serve`. CI báo lỗi khi PR sửa file migration đã có trên `main`, hoặc thêm file có tên không khớp `^[0-9]{5}_[a-z0-9_]+\.sql$` hay có số không lớn hơn migration mới nhất.
- [ ] **Step 6: Commit** `feat(server): add database schema and test harness`

### Task 4: Đăng nhập và phân quyền (UC-01)

**Files:**
- Create: `server/internal/auth/{password,limits,session,permission,service}.go`, `server/internal/apierr/apierr.go`, `server/internal/audit/audit.go`, `server/internal/httpapi/{server,middleware,validate,errors,auth,meta,staff,menu}.go`, `server/internal/db/migrations/00002_login_attempt_limits.sql`
- Modify: `server/cmd/coffee-server/main.go`
- Test: `server/internal/auth/service_test.go`, `server/internal/httpapi/auth_test.go`

**Interfaces:**
- Consumes: Task 2, 3.
- Produces:
  - `auth.Permission` và hằng số `StaffManage`, `MenuManage`, `MenuAvailability`, `MenuRead`; `auth.PermissionsFor(roles []string) []Permission`. Mọi vai trò có `menu.read`; `barista` thêm `menu.availability`; `manager` có tất cả.
  - `auth.Principal{StaffID uuid.UUID; Username, DisplayName string; Roles []string}`; `auth.PrincipalFrom(ctx) (Principal, bool)`.
  - `auth.DefaultHasher().Hash(ctx, password string) (string, error)`: chờ chỗ băm theo `ctx`, quá tải thì trả 503. `auth.NormalizePassword(string) string`: gọi trước khi tính độ dài. `auth.RevokeSessions(ctx, tx pgx.Tx, staffID uuid.UUID) error`.
  - `auth.WithSession(ctx, auth.Session{ID uuid.UUID; Principal Principal}) context.Context`: test của service dùng để tạo người gọi. `Principal.Can(Permission) bool`.
  - `audit.Record(ctx, tx pgx.Tx, e audit.Entry) error`; tự lấy người thực hiện và `request_id` từ context.
  - `httpapi.New(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger) http.Handler`.
  - `apierr.Error{Status int; Code, Message, Field string}`: service trả lỗi này dạng giá trị, middleware đổi sang JSON. Nằm ở package riêng vì `httpapi` import các service; `httpapi.APIError` là alias. Lỗi khác trả `internal`, chi tiết chỉ vào log.
  - Lệnh `coffee-server serve` và `coffee-server create-manager --username --display-name`, đọc mật khẩu từ stdin.

Giá trị đã chốt:

- Argon2id 64 MiB, 3 vòng, 2 luồng. Số lần băm đồng thời là `GOMAXPROCS/2`, tối thiểu 1, tối đa 4.
- Mật khẩu 10–128 ký tự, chuẩn hóa NFC trước khi kiểm tra độ dài và băm. Token 32 byte ngẫu nhiên, database lưu SHA-256. Phiên 12 giờ.
- Mỗi IP có tối đa 2 yêu cầu đăng nhập được xử lý cùng lúc, chờ tối đa 1 giây rồi trả 429. Giới hạn này đứng trước mọi truy vấn database và phép băm.
- Trong 15 phút, quá 5 lần sai theo cặp tên đăng nhập + IP, hoặc quá 100 lần sai của một IP trên mọi tên, thì trả 429. Đăng nhập đúng xóa các lần sai của đúng cặp tên + IP đó, nhưng chúng vẫn tính vào tổng của IP.
- Đổi mật khẩu sai mật khẩu hiện tại quá 5 lần trong 15 phút cũng trả 429, tính theo nhân viên trên mọi IP.
- IP chỉ lấy từ `X-Forwarded-For` khi kết nối đến từ `TRUSTED_PROXIES`, và được chuẩn hóa bằng `Unmap()` và `WithZone("")`. Khi đếm và giới hạn, IPv6 được đưa về mạng /64.
- Không kết nối được database trả 503 `unavailable`. Header tối đa 16 KB. Server không khởi động khi một operation thiếu `x-permission` mà không nằm trong danh sách được phép.

- [ ] **Step 1: Viết test:**
  - `TestLoginSuccess`: token gọi được `getMe`; database không chứa token gốc.
  - `TestLoginSameErrorForUnknownUser`: sai tên và sai mật khẩu cùng trả 401 `invalid_credentials`; cả hai đều chạy phép băm.
  - `TestLoginThrottled`: lần sai thứ 6 trả 429; IP khác vẫn đăng nhập được.
  - `TestSpoofedForwardedForIgnored`.
  - `TestLoginIPNormalized`: `::ffff:192.0.2.1` và `192.0.2.1` tính là một IP; IPv6 có zone vẫn ghi và đếm được, và hai địa chỉ cùng /64 tính là một.
  - `TestInactiveStaffRejectedImmediately`: khóa tài khoản xong, token cũ trả 401.
  - `TestExpiredSession`, `TestLogoutRevokesToken`.
  - `TestChangePasswordRevokesOtherSessions`: phiên hiện tại còn, phiên khác mất.
  - `TestChangePasswordThrottled`: sai mật khẩu hiện tại lần thứ 6 trả 429.
  - `TestEveryOperationEnforcesPermission`: duyệt mọi operation trong OpenAPI với từng vai trò, so với bảng quyền của Task 2; không có token thì 401, thiếu quyền thì 403. So theo method và đường dẫn, vì `GetSpec()` viết hoa chữ đầu của `operationId`.
  - `TestValidationUsesContract`: `PUT` món thiếu `variants[0].price` trả 400, `field = "variants[0].price"`; giá `35.5` và UUID sai trả 400 dạng JSON `Error`; tên chỉ có khoảng trắng bị từ chối; chuỗi có U+0000 trả 400, không phải 500; yêu cầu sai mà không có token vẫn trả 401; đường dẫn lạ (404) và sai method (405) trả JSON `Error`.
  - `TestSecretsNotLogged`: log không chứa mật khẩu hoặc token.
  - `TestReadyzFailsWithoutDatabase`: `/healthz` 200, `/readyz` 503.
- [ ] **Step 2: Chạy** `cd server && go test ./internal/auth ./internal/httpapi`, mong đợi FAIL.
- [ ] **Step 3: Viết code.** Vai trò đọc từ database ở mỗi yêu cầu. Operation chưa có code trả 501 `not_implemented` sau bước kiểm tra quyền. Middleware theo thứ tự: request ID, log JSON, bắt panic, giới hạn body 1 MiB, timeout, xác thực, quyền, kiểm tra yêu cầu theo `GetSpec()`. Tên và tên đăng nhập được cắt khoảng trắng hai đầu trước khi kiểm tra độ dài. Mọi lỗi mặc định của code sinh ra (body, tham số, 404, 405) đổi sang JSON `Error`, có `field` dạng `variants[0].price` khi xác định được trường. `serve` dừng êm khi nhận SIGTERM.
- [ ] **Step 4: Chạy lại** với `-race`, mong đợi PASS.
- [ ] **Step 5: Commit** `feat(server): add login, sessions and permissions`

### Task 5: API nhân viên (UC-24)

**Files:**
- Create: `server/internal/staff/service.go`, `server/internal/httpapi/staff.go`
- Test: `server/internal/staff/service_test.go`, `server/internal/httpapi/staff_test.go`

**Interfaces:**
- Consumes: `auth.DefaultHasher().Hash`, `auth.RevokeSessions`, `audit.Record`, `db.InTx`, `apierr.Error`.
- Produces: các operation `listStaff`, `createStaff`, `updateStaff`, `resetStaffPassword` hoạt động.

- [ ] **Step 1: Viết test:**
  - `TestCreateStaffCanLogin`; `TestUsernameCaseInsensitive`: có `lan` thì tạo `LAN` trả 409 `duplicate_name`.
  - `TestStaffNeedsRole`: `roles` rỗng trả 400, `field = "roles"`.
  - `TestCannotRemoveLastManager`: khóa hoặc bỏ vai trò quản lý cuối cùng trả 409 `last_manager`.
  - `TestConcurrentManagerRemoval`: hai quản lý khóa nhau cùng lúc thì đúng một yêu cầu thành công.
  - `TestResetPasswordRevokesSessions`.
  - `TestStaffChangesAudited`: có before và after, không chứa mật khẩu hay mã băm.
  - `TestStaffEmptyListsAreArrays`: danh sách rỗng trong phản hồi là `[]`, không phải `null`.
- [ ] **Step 2: Chạy**, mong đợi FAIL với 501.
- [ ] **Step 3: Viết code.** Service trả `apierr.Error`, không import `httpapi`. Gọi `auth.DefaultHasher().Hash(ctx, ...)` trước khi mở transaction, để không giữ kết nối trong lúc chờ băm. Khi khóa hoặc đặt lại mật khẩu, sửa dòng `users` trước rồi mới gọi `RevokeSessions` trong cùng transaction, để lần đăng nhập đang chạy không tạo được phiên mới. Kiểm tra quản lý cuối cùng trong transaction có `pg_advisory_xact_lock` dùng chung cho mọi thay đổi vai trò và trạng thái.
- [ ] **Step 4: Chạy lại** với `-race -count=5` cho test đồng thời, mong đợi PASS.
- [ ] **Step 5: Commit** `feat(server): add staff management`

### Task 6: API menu (UC-22)

**Files:**
- Create: `server/internal/menu/{service,name}.go`, `server/internal/httpapi/menu.go`
- Test: `server/internal/menu/{service,name}_test.go`, `server/internal/httpapi/menu_test.go`

**Interfaces:**
- Consumes: như Task 5.
- Produces: các operation menu hoạt động; `menu.NameKey(string) string` cho cột `name_key`.

- [ ] **Step 1: Viết test:**
  - `TestNameKey`: `"Bạc  xỉu "` dạng NFD và `"bạc xỉu"` dạng NFC cho cùng khóa; `"Bác xỉu"` cho khóa khác.
  - `TestCreateProductWithVariants`: size M 35000, L 45000 đọc lại đúng thứ tự và giá.
  - `TestProductNeedsActiveVariant`: không có size đang bán trả 400, `field = "variants"`.
  - `TestUpdateProductVersionConflict`: hai lần `PUT` cùng `version`, lần sau 409 `version_conflict`, dữ liệu là của lần đầu.
  - `TestRemovedVariantIsDeactivated`: size không còn trong `PUT` chuyển `active = false`, ID giữ nguyên.
  - `TestVariantOfOtherProductRejected`: gửi ID size của món khác trả 400, `field = "variants[0].id"`; tương tự `modifiers[0].id` với nhóm.
  - `TestDuplicateChildNames`: hai size hoặc hai tùy chọn trùng tên trong một yêu cầu trả 409 `duplicate_name`, `field` là `variants[1].name` hoặc `modifiers[1].name`.
  - `TestSwapChildNames`: một `PUT` đổi chéo tên hai size thì lưu được, ID giữ nguyên.
  - `TestInactiveChildReused`: thêm lại size hoặc tùy chọn đã ngừng dùng, không kèm `id`, thì giữ ID cũ với giá mới; tên của món, danh mục, nhóm ngừng dùng thì trả 409 và `message` nói mục đó đang ngừng dùng.
  - `TestModifierGroupOrderKept`: `modifier_group_ids` đọc lại đúng thứ tự đã gửi; ID trùng trả 400, `field = "modifier_group_ids"`, kể cả khi hai ID chỉ khác nhau chữ hoa và chữ thường.
  - `TestUpdateMissingProduct`: món không tồn tại trả 404, kể cả khi `category_id` cũng không tồn tại.
  - `TestGroupNeedsEnoughModifiers`: nhóm đang dùng có ít tùy chọn đang dùng hơn `min_select` trả 400, `field = "min_select"`.
  - `TestMenuHidesInactive`: mặc định ẩn món và danh mục ngừng dùng; `include_inactive=true` chỉ có tác dụng với `menu.manage`.
  - `TestEmptyMenuReturnsArrays`: danh sách rỗng là `[]`, không phải `null`.
  - `TestBaristaTogglesSoldOut`: barista tắt được món nhưng `updateProduct` trả 403.
  - `TestPriceChangeAudited`: nhật ký có giá cũ và mới.
- [ ] **Step 2: Chạy**, mong đợi FAIL.
- [ ] **Step 3: Viết code.** Service trả `apierr.Error`, không import `httpapi`. So ID trùng sau khi đã parse UUID, vì `uniqueItems` của hợp đồng so theo chuỗi. Kiểm tra món tồn tại (404) trước khi kiểm tra danh mục (400). `NameKey`: NFC, gộp khoảng trắng, chữ thường. `PUT` thay cả món trong một transaction: chạy `SET CONSTRAINTS ... DEFERRED` trước khi sửa size, tùy chọn hoặc thứ tự nhóm, sửa xong thì chạy với `IMMEDIATE` để lỗi trùng tên hiện ra trước khi commit. Đổi `sold_out` không tăng `version`, để barista không làm hỏng form quản lý đang sửa. `getMenu` dùng số truy vấn cố định, không theo số món.
- [ ] **Step 4: Chạy lại** với `-race`, mong đợi PASS.
- [ ] **Step 5: Commit** `feat(server): add menu management`

### Task 7: Khung app desktop và đăng nhập

**Files:**
- Create: `desktop/internal/backend/{backend,session,fake}.go`, `desktop/internal/screens/login/login.go`, `desktop/internal/screens/shell/shell.go`
- Modify: `desktop/main.go`, `desktop/main_test.go`
- Test: `desktop/internal/backend/backend_test.go`, `desktop/internal/screens/{login,shell}/*_test.go`

**Interfaces:**
- Consumes: `api/client`.
- Produces:
  - `backend.API`: interface có một phương thức cho mỗi operation của Task 2, dạng `Login(ctx context.Context, username, password string) (client.Staff, error)`, dùng kiểu của `client`.
  - `backend.New(serverURL string, secrets SecretStore) (*Backend, error)` hiện thực `API`; `backend.Fake` cho test, có thể đặt lỗi và giữ yêu cầu chưa trả lời.
  - `backend.Error{Code, Message, Field string}`, `backend.ErrOffline`, `backend.ErrUnauthenticated`.
  - `backend.Session{Staff *ui.Signal[*client.Staff]; Online *ui.Signal[bool]; NeedsLogin *ui.Signal[bool]}`.
  - `backend.Run[T any](c *ui.Context, call func(context.Context) (T, error), done func(T, error))`: chạy ngoài luồng chính, trả kết quả qua `c.Post`, hủy khi màn hình đóng. `call` chỉ chạy một lần; từng yêu cầu bên trong tự gửi lại sau khi đăng nhập lại.
  - `shell.Screen{ID, Title, Permission string; View func()}`; `shell.View(session *backend.Session, screens []shell.Screen) func()`.

- [ ] **Step 1: Viết test:**
  - `TestRejectsPlainHTTP`: chỉ nhận `https://`, trừ `http://localhost` và `http://127.0.0.1`.
  - `TestTokenKeptInSecrets`: token chỉ nằm trong `SecretStore`, đọc lại được khi mở app; đăng xuất thì xóa.
  - `TestSecretStoreUnavailable`: kho bí mật lỗi thì vẫn đăng nhập được trong phiên hiện tại.
  - `TestLoginFlow`: nhập tên, mật khẩu, bấm "Đăng nhập" thì thấy tên nhân viên.
  - `TestLoginErrors`: hiện "Tên đăng nhập hoặc mật khẩu không đúng" và "Không kết nối được máy chủ" đúng trường hợp; tên đăng nhập được giữ lại.
  - `TestShellShowsAllowedScreens`: barista không thấy "Nhân viên".
  - `TestOfflineBanner`: mất mạng thì hiện "Mất kết nối", có lại thì ẩn.
  - `TestUpdateRequired`: app cũ hơn `min_desktop_version` hiện yêu cầu cập nhật và không cho đăng nhập.
  - `TestNilSlicesSentAsArrays`: `backend.New` gọi server HTTP thật trong test (`httptest`); tạo món không có nhóm tùy chọn gửi `[]`, không phải `null`.
  - `TestUndeclaredStatus`: 413, 501, 503 có JSON `Error` thì thành `backend.Error` đúng mã; thân không phải JSON thì thành lỗi chung.
  - Mọi test màn hình kiểm tra `tt.Untracked()` rỗng.
- [ ] **Step 2: Chạy** `cd desktop && go test ./...`, mong đợi FAIL.
- [ ] **Step 3: Viết code.** Backend đổi slice `nil` thành `[]` trước khi gửi, và đọc `Body` khi gặp trạng thái ngoài hợp đồng. Khóa bí mật: `session:<serverURL>`. Địa chỉ server mặc định gán bằng `-ldflags`; sửa được ở mục "Máy chủ" trên màn đăng nhập, lưu trong `config.json` tại `mygo.PathUserData`. Kiểm tra kết nối qua `getMeta` mỗi 10 giây, timeout yêu cầu 10 giây. Khi `NeedsLogin`, hiện hộp thoại đăng nhập **đè lên** màn hiện tại, không đóng màn đó; đăng nhập bằng tài khoản khác thì mới đóng.
- [ ] **Step 4: Chạy lại** và `go tool mygo vet .`, mong đợi PASS và không có cảnh báo.
- [ ] **Step 5: Mở app thật** bằng `go tool mygo dev`, chụp màn đăng nhập ở 1280×800, sáng và tối, đính kèm báo cáo.
- [ ] **Step 6: Commit** `feat(desktop): add login and app shell`

### Task 8: Màn hình nhân viên

**Files:**
- Create: `desktop/internal/screens/staff/{list,form,lock,roles}.go`, `desktop/internal/search/search.go`
- Modify: `desktop/main.go` (đăng ký màn hình)
- Test: `desktop/internal/screens/staff/{staff,form,review}_test.go`, `desktop/internal/search/search_test.go`

**Interfaces:**
- Consumes: `backend.API`, `backend.Fake`, `backend.Run`, `shell.Screen{ID, Title, Permission string; Icon *ui.SVG; View func()}`, các thành phần của `look`, `icon`, `uitest`; `unsaved.Declare(func() unsaved.Question)` và `unsaved.Ask(c *ui.Context, next func())`, với `unsaved.Question{Title, Message, Action string}` (Task 9 làm).
- Produces: `staff.View(api backend.API, session *backend.Session) func()`. Màn cần phiên để biết tài khoản nào là của chính mình. Dùng chung với các màn sau: `search.Fold(text string) string`, `search.Matches(text, query string) bool`; `backend.Unclear(err error) bool`, `backend.Forbidden(err error) bool`; `look.Stale(busy *ui.Signal[bool], retry func())`, `look.Buttons(content func())`, `look.Search(label, placeholder string, query *ui.Signal[string])`, `look.IgnoreHeld(el ui.Element, keys ...ui.Key)`, `look.Toasts()`.

- [ ] **Step 0:** Nạp skill `ui-ux-pro-max`, đọc `design-system/coffee-pos/MASTER.md`.
- [ ] **Step 1: Viết test:** `TestCreateStaff` (thêm "Lan", vai trò Thu ngân, thấy trong bảng); `TestDoubleSaveSendsOnce` (giữ yêu cầu, bấm "Lưu" ba lần, `Fake` nhận đúng một lần gọi, nút bị khóa trong lúc chờ); `TestServerFieldErrorShown` (lỗi `duplicate_name` hiện dưới ô tên đăng nhập, form không đóng); `TestLastManagerMessage`; `TestLockAsksConfirmation`; `TestLoadErrorHasRetry`; `TestUnsavedAsks` (đang sửa dở thì chọn người khác, đổi màn và đăng xuất đều hỏi; dựng trong `shell.View`).
- [ ] **Step 2: Chạy**, mong đợi FAIL.
- [ ] **Step 3: Viết màn hình**: bảng tên, tên đăng nhập, vai trò, trạng thái; nút "Thêm nhân viên", "Sửa", "Khóa"/"Mở khóa", "Đặt lại mật khẩu". Bố cục theo mục 5 của MASTER: `look.Header`, bảng, và `look.Detail` bên phải để xem và sửa. Khung chi tiết đang mở thì "Thêm nhân viên" dùng `look.Secondary`. "Khóa" trong khung chi tiết là `look.DangerOutline`; "Khóa" và "Mở khóa" đều hỏi lại bằng `look.Confirm`, xong thì focus về hàng trong bảng. Form khai báo nội dung chưa lưu bằng `unsaved.Declare`, và "Đóng", "Hủy", chọn người khác đi qua `unsaved.Ask`, không dựng hộp hỏi riêng. Lưu xong thì cập nhật bảng bằng kết quả server trả về, rồi tải lại danh sách bằng một `Run` khác: gộp vào cùng `call` thì tải lại lỗi sẽ bị báo thành lưu lỗi. Icon `icon.Users`. `PATCH` chỉ gửi trường người dùng đã sửa, vì nhân viên không có `version`: gửi cả form sẽ ghi đè thay đổi của người khác. Vai trò được gửi cả danh sách, nên đọc lại ngay trước khi ghi và chỉ áp các ô người dùng đã đổi, nếu không thì cấp lại quyền vừa bị thu hồi. Với tài khoản của chính mình, "Đặt lại mật khẩu" dẫn sang đổi mật khẩu, vì đặt lại sẽ làm mất cả phiên đang dùng.
- [ ] **Step 4: Chạy lại** và `go tool mygo vet .`, mong đợi PASS.
- [ ] **Step 5: Commit** `feat(desktop): add staff screen`

### Task 9: Màn hình menu

**Files:**
- Create: `desktop/internal/money/money.go`, `desktop/internal/screens/menu/{list,product_form,groups}.go`
- Modify: `desktop/main.go`
- Test: `desktop/internal/money/money_test.go`, `desktop/internal/screens/menu/menu_test.go`

**Interfaces:**
- Consumes: như Task 8.
- Produces: `money.Format(int64) string` (`35000` → `35.000đ`), `money.Parse(string) (int64, error)`; `menu.View(api backend.API, session *backend.Session) func()`. Màn hình hỏi quyền bằng `session.Can` ngay trong binding, để đổi vai trò có hiệu lực mà không dựng lại màn.

- [ ] **Step 0:** Nạp skill `ui-ux-pro-max`, đọc `design-system/coffee-pos/MASTER.md`.
- [ ] **Step 1: Viết test:**
  - `TestParse`: `35000`, `35.000`, `35,000`, `35 000`, `35k`, `35.000đ`, `35.000 VND` → 35000. `35.5`, `3.5k`, `35.000,00`, `-1`, `abc`, rỗng, `100.000.001` → lỗi.
  - `TestCreateProduct`: "Bạc xỉu", M 35.000, L 45.000, `Fake` nhận đúng số nguyên.
  - `TestTinyPriceIsRefused`: `35` báo ngay dưới ô và không gửi; `0` thì gửi được.
  - `TestInvalidPriceStaysInForm`: lỗi hiện ở ô giá và không gửi yêu cầu.
  - `TestVersionConflict`: hiện "Món này vừa được người khác sửa", nội dung đang nhập còn nguyên, có nút "Tải bản mới" ngay trên "Lưu".
  - `TestSessionExpiryKeepsForm`: phiên hết hạn lúc đang lưu; đăng nhập lại thì yêu cầu lưu tự gửi lại đúng một lần, form còn nội dung và lưu được, không có hộp thoại nào đè lên hộp đăng nhập lại.
  - `TestBaristaSeesOnlyAvailability`: có công tắc "Hết hàng", không có nút "Sửa".
  - `TestSearchIgnoresDiacritics`: gõ `bac xiu` ra "Bạc xỉu"; gõ `den da` ra "Đen đá".
  - `TestInactiveGroupLinkKept`: món có nhóm đang ngừng dùng, đổi tên món rồi lưu, `Fake` vẫn nhận ID của nhóm đó.
- [ ] **Step 2: Chạy**, mong đợi FAIL.
- [ ] **Step 3: Viết màn hình**: danh mục bên trái, bảng món bên phải, form món (tên, danh mục, mô tả, size và giá, nhóm tùy chọn), tab quản lý nhóm tùy chọn. Form đọc bằng `include_inactive=true`, nằm trong `look.Detail`; chọn danh mục bằng `look.Select` (test dùng `uitest.Choose`), xác nhận bằng `look.Confirm`. Khung chi tiết đang mở thì nút ở đầu màn hình dùng `look.Secondary`. Icon `icon.Coffee`.
- [ ] **Step 4: Chạy lại** và `go tool mygo vet .`, mong đợi PASS. Chụp màn hình thật ở 1280×800.
- [ ] **Step 5: Commit** `feat(desktop): add menu screen`

### Task 10: Đóng gói, triển khai và sao lưu

**Files:**
- Create: `server/Dockerfile`, `.dockerignore`, `deploy/compose.yaml`, `deploy/compose.local.yaml`, `deploy/Caddyfile`, `deploy/env.example`, `deploy/bin/{deploy,backup,restore}.sh`, `docs/runbooks/{deploy,restore}.md`
- Test: `deploy/test/deploy_test.sh`

**Interfaces:**
- Consumes: lệnh `migrate`, `serve`; `/readyz`. Nhánh của Task 4 chưa merge thì viết trước Dockerfile và script, chạy test sau khi merge.
- Produces: `deploy/bin/deploy.sh <image@sha256:digest>`: thoát 0 khi bản mới sẵn sàng, 1 khi đã quay lại bản trước, 2 khi tham số sai. Bản đang chạy ghi ở `/opt/coffee-pos/<env>/current`.

- [ ] **Step 1: Viết test** chạy trên Docker cục bộ: triển khai bản tốt; triển khai bản có `/readyz` lỗi thì thoát 1 và bản trước vẫn phục vụ; tham số không phải digest thì thoát 2 và không đổi gì; sao lưu, xóa database thử, khôi phục, số nhân viên và món khớp.
- [ ] **Step 2: Chạy** `deploy/test/deploy_test.sh`, mong đợi FAIL.
- [ ] **Step 3: Viết Dockerfile** nhiều tầng, biên dịch chéo bằng `$BUILDPLATFORM`, image cuối distroless, chạy không phải root.
- [ ] **Step 4: Viết Compose và script.** Chỉ Caddy mở cổng 80, 443; PostgreSQL chỉ trong mạng nội bộ; giới hạn CPU và RAM. `deploy.sh`: khóa chống chạy trùng, sao lưu, `migrate`, đổi image, chờ `/readyz` tối đa 60 giây, lỗi thì quay lại image trước. `backup.sh`: `pg_dump -Fc`, mã hóa, gửi đến đích trong biến môi trường, giữ 30 ngày, thoát khác 0 khi thiếu đích ở production.
- [ ] **Step 5: Chạy lại**, mong đợi PASS; `shellcheck deploy/bin/*.sh` sạch. Thêm test này vào CI.
- [ ] **Step 6: Commit** `feat(deploy): add images, rollback and backups`

### Task 11: CD staging và bảo mật

**Files:**
- Create: `.github/workflows/{staging,security}.yml`, `.github/dependabot.yml`, `docs/runbooks/staging-setup.md`

**Interfaces:**
- Consumes: `deploy.sh`, `ci-ok`.
- Produces: image `ghcr.io/lehieu2003/coffee-pos-server`; environment `staging` với biến `STAGING_ENABLED`, `STAGING_URL`, `STAGING_HOST`, `STAGING_USER` và bí mật `STAGING_SSH_KEY`, `STAGING_KNOWN_HOSTS`.

- [ ] **Step 1: Viết `staging.yml`**, chạy sau khi CI trên `main` thành công, dùng đúng commit đã qua CI: build `amd64` và `arm64`, đẩy GHCR kèm SBOM và provenance, quét bằng Trivy (chặn lỗi `HIGH`, `CRITICAL` đã có bản vá), SSH gửi digest, smoke test `/readyz` và kiểm tra `getMeta` trả đúng commit. Không hủy lượt đang triển khai. Khi `STAGING_ENABLED` khác `true`, vẫn build và quét nhưng bỏ qua triển khai, ghi rõ trong tóm tắt.
- [ ] **Step 2: Viết `security.yml`** cho PR và hằng tuần: `govulncheck`, `gitleaks` toàn lịch sử. Job của PR được nối vào `ci-ok`. Dependabot cho Go, Docker, Actions; bỏ qua MyGo vì nâng cấp phải có chủ đích.
- [ ] **Step 3: Viết `staging-setup.md`**: tạo người dùng `deploy`, khóa SSH chỉ chạy được `deploy.sh` (`command=`, `restrict`), DNS, tường lửa, file môi trường, `create-manager`, cài lịch sao lưu.
- [ ] **Step 4: Kiểm tra** `actionlint` sạch; build image hai kiến trúc và quét được trên máy.
- [ ] **Step 5: Commit** `ci: deploy staging and scan for vulnerabilities`

### Task 12: Nghiệm thu bước 1

**Files:**
- Create: `desktop/internal/e2e/{e2e,server,window}_test.go` (build tag `e2e`), `desktop/internal/app/app.go` (tách từ `desktop/main.go`), `docs/acceptance/buoc-1.md`
- Modify: `desktop/main.go`, `Makefile` (`make e2e`), `.github/workflows/ci.yml`

- [ ] **Step 1: Viết `TestFoundation`**: khởi động server thật bằng Compose, tạo quản lý bằng CLI; qua `ui.NewTester` và `backend.New` thật, quản lý đăng nhập, tạo barista và món "Bạc xỉu"; barista đăng nhập, đánh dấu hết hàng, không thấy màn "Nhân viên"; quản lý khóa barista thì phiên của barista phải đăng nhập lại.
- [ ] **Step 2: Chạy** `make e2e`, mong đợi PASS; thêm vào CI.
- [ ] **Step 3: Diễn tập trên GitHub:** PR có test lỗi làm `ci-ok` đỏ; merge PR tốt làm image mới xuất hiện trên GHCR. Khi staging đã bật: bản mới tự lên, và bản lỗi có chủ đích tự quay lại.
- [ ] **Step 4: Ghi kết quả** vào `buoc-1.md`: lệnh, kết quả, ảnh chụp, phần chưa kiểm tra được.
- [ ] **Step 5: Commit** `test: add foundation acceptance`

## Việc của chủ dự án

| Khi nào | Cần gì |
|---|---|
| Đã có | Repo công khai `lehieu2003/coffee-pos`; được phép commit, push, mở PR, merge khi CI xanh |
| Trước khi bật staging | Tên miền trỏ về VPS và quyền SSH để cài đặt lần đầu |

## Phần của spec chuyển sang bước sau

- Bước 2: `Idempotency-Key`, giữ giỏ hàng khi mất mạng, SSE cho đơn.
- Bước 3: Mosquitto, firmware, pager giả lập và CI của chúng.
- Bước 5: màn hình xem nhật ký (dữ liệu được ghi từ bước 1), metrics và cảnh báo.
- Bước 6: production, bộ cài và tự cập nhật desktop, app khách. Cổng duyệt production cần kiểm tra lại theo gói GitHub đang dùng.
