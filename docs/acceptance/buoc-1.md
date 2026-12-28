# Nghiệm thu bước 1: Nền tảng

Ngày: 2026-12-27. Phạm vi: bước 1 trong [thiết kế](../superpowers/specs/2026-12-26-coffee-pos-design.md) (UC-01, UC-22, UC-24), theo [kế hoạch](../superpowers/plans/2026-12-26-buoc-1-nen-tang.md).

**Cập nhật 2026-12-28:** giao diện đã chuyển sang React ở Task 13 của bước 2, và giao diện native cùng test của nó đã bị xóa. Mục 2, 3 và 7 trỏ đến test hiện có; các kết quả ghi ngày 2026-12-27 là của bản native.

**Kết quả:** phần chạy được trên máy và trên CI đã đạt. Diễn tập trên GitHub cũng đạt; còn chờ staging, xem [mục 4](#4-diễn-tập-trên-github-và-staging). Những gì chưa kiểm tra được nằm ở [mục 5](#5-chưa-kiểm-tra-được).

## 1. Tự thử trong 10 phút

Dành cho chủ quán, trên máy Mac. Máy cần có Docker Desktop đang chạy, Go và mã nguồn của repo. Lần đầu lâu hơn vì phải tải thêm về.

**Bật máy chủ.** Mở Terminal ở thư mục của repo:

```sh
make local-up
```

Đúng khi lệnh kết thúc mà không có chữ `Error`.

**Tạo tài khoản quản lý.** Máy hỏi `Mật khẩu:`, bạn gõ từ 10 ký tự trở lên rồi Enter. Chữ không hiện ra lúc gõ là bình thường.

```sh
docker exec -it coffee-pos-local-server-1 /coffee-server create-manager --username chuquan --display-name "Chủ Quán"
```

Đúng khi hiện `Đã tạo quản lý chuquan`.

**Mở app** ở một cửa sổ Terminal thứ hai, cũng tại thư mục của repo, và để yên cửa sổ đó:

```sh
cd desktop && go tool mygo dev
```

macOS có thể hỏi quyền dùng Keychain (chuỗi khóa). Bấm "Luôn cho phép" để app nhớ đăng nhập.

| # | Bấm gì | Phải thấy |
|---|---|---|
| 1 | Nhập `chuquan` và mật khẩu, bấm **Đăng nhập** | Tên "Chủ Quán" và "Đã kết nối" ở góc dưới bên trái |
| 2 | **Thêm danh mục**, nhập `Cà phê`, bấm **Lưu** | "Đã lưu Cà phê" |
| 3 | **Thêm món**: tên `Bạc xỉu`, danh mục `Cà phê`, size `M`, giá `35.000`, bấm **Lưu** | Món nằm trong bảng, giá 35.000đ |
| 4 | **Nhân viên** → **Thêm nhân viên**: `Lan`, tên đăng nhập `lan`, một mật khẩu, đánh dấu **Pha chế**, bấm **Lưu** | Lan nằm trong bảng, "Đang làm việc" |
| 5 | **Đăng xuất**, rồi đăng nhập bằng `lan` | Chỉ có màn Menu; không có "Nhân viên", không có nút thêm hay sửa món |
| 6 | Gạt công tắc **Hết hàng** của Bạc xỉu | Nhãn "Hết hàng" hiện cạnh công tắc |
| 7 | Ở Terminal thứ nhất, chạy `make local-down`, chờ khoảng 10 giây | App báo "Mất kết nối" |
| 8 | Chạy lại `make local-up`, chờ khoảng 10 giây | App tự về "Đã kết nối"; món vẫn còn và vẫn hết hàng |
| 9 | **Đăng xuất**, đăng nhập `chuquan`, mở **Nhân viên**, chọn Lan, bấm **Khóa tài khoản** hai lần | "Đã khóa tài khoản Lan" |
| 10 | **Đăng xuất**, thử đăng nhập bằng `lan` | "Tên đăng nhập hoặc mật khẩu không đúng" |
| 11 | Đăng nhập lại bằng `chuquan`, đóng app, rồi chạy lại lệnh mở app | Vào thẳng màn hình, không hỏi mật khẩu |

**Dọn dẹp:** bấm **Đăng xuất**, nhấn Ctrl+C ở Terminal thứ hai, rồi chạy các lệnh dưới. Lệnh thứ hai xóa hẳn dữ liệu vừa thử.

```sh
make local-down
docker volume rm coffee-pos-local_postgres-data
```

Các lệnh và 11 bước trên đã được chạy đúng thứ tự này ngày 2026-12-27 trên macOS, với cửa sổ app và Keychain thật. Lúc đó màn hình máy đang khóa, nên việc bấm nút do công cụ automation của MyGo làm, không phải tay người.

## 2. App thật với server thật

`make e2e` chạy [`foundation.spec.ts`](../../desktop/frontend/e2e/foundation.spec.ts), từ đây gọi là "foundation": server là image build từ `server/Dockerfile`, chạy sau Caddy với PostgreSQL bằng các file trong `deploy/`; quản lý đầu tiên tạo bằng lệnh `create-manager`; ba người dùng ba trình duyệt riêng, Chromium rồi WebKit, mở đúng giao diện đã build. Phần Go của app (`bridge`) chạy thật qua `webhost`; chỉ cửa sổ và kho khóa của hệ điều hành được thay. Cửa sổ thật có `make test-window` kiểm tra.

| Phần | Kiểm tra |
|---|---|
| Đăng nhập | Sai mật khẩu thì báo lỗi, đúng thì vào |
| Tạo món | Bạc xỉu M 35.000, L 45.000; database có đúng 35000 và 45000 |
| Barista | Không thấy "Nhân viên", nút thêm, form sửa; đánh dấu hết hàng thì quản lý cũng thấy |
| Gọi thẳng API bằng token của barista | Đổi giá, thêm món, xem nhân viên, tự lên quản lý đều bị 403 `forbidden`; database không đổi |
| Mất kết nối | Xóa hết container: app báo "Mất kết nối", công tắc trở về trạng thái server đã xác nhận |
| Khởi động lại | Nhân viên, menu, nhật ký còn nguyên; app tự kết nối và tải lại, không ai phải đăng nhập lại |
| Thu hồi vai trò | Người kia đang sửa ở màn Nhân viên rồi bấm Lưu: bị từ chối, màn đóng và nói lý do; database không đổi |
| Khóa tài khoản | Barista đang dùng bị đòi đăng nhập lại và không đăng nhập được; thao tác lúc đó không được ghi |
| Nhật ký | Khớp toàn bộ 10 dòng: ai, việc gì, trước và sau. Việc bị từ chối không có dòng nào. Không sửa, không xóa được |
| Bí mật | Mật khẩu và token không có trong log hay nhật ký |

Kết quả ngày 2026-12-27:

- Bản native, chạy 10 lần liên tiếp: 10/10 đạt, mỗi lần khoảng 16 giây trên máy phát triển.
- Trên CI: xem job `e2e` của PR nghiệm thu.
- Cố ý làm hỏng 5 chỗ, test đều báo lỗi đúng phần: cho barista quyền sửa menu; nhật ký ghi sai giá trị trước; khóa mà không hủy phiên; app không kiểm tra lại kết nối; app không đọc lại quyền.
- Test lỗi, hoặc bị ngắt bằng Ctrl+C và SIGTERM: không còn container, volume, mạng hay image nào sót lại. Bị `kill -9` thì không tự dọn được.

## 3. Đối chiếu yêu cầu

Tên bắt đầu bằng `Test` là test của Go; tên file `.test.ts`, `.test.tsx` và `.spec.ts` là test của giao diện. Tất cả chạy trong CI của mỗi PR đổi phần đó.

### Đăng nhập và phân quyền (UC-01; mục 4, 9)

| Yêu cầu | Bằng chứng | PR |
|---|---|---|
| Đăng nhập, đăng xuất | foundation, `TestLoginSuccess`, `TestLogoutRevokesToken` | #4, #5 |
| Server kiểm tra quyền ở mọi API | `TestEveryOperationEnforcesPermission` duyệt mọi operation với từng vai trò; foundation | #5 |
| Một người có nhiều vai trò, đổi có hiệu lực ngay | `TestPermissionsFor`, `TestRoleChangeAppliesToOpenSession` | #5 |
| Khóa tài khoản làm mất phiên ngay | `TestInactiveStaffRejectedImmediately`, foundation | #5, #7 |
| Quản lý đầu tiên tạo bằng lệnh trên server | `TestCreateManagerCommand`, foundation | #5 |
| Không khóa được quản lý cuối cùng | `TestCannotRemoveLastManager`, `TestConcurrentManagerRemoval` | #7 |
| Argon2id; token lưu dạng băm | `TestHashPassword`, `TestLoginSuccess` | #5 |
| Token ở desktop nằm trong kho bí mật | `TestForwardsWithToken`, `TestTokenNeverReachesPage`; Keychain thật: bước 11 của mục 1 | #4 |
| Giới hạn số lần đăng nhập | `TestLoginThrottled`, `TestSpoofedForwardedForIgnored` | #5 |

### Nhân viên (UC-24) và menu (UC-22)

| Yêu cầu | Bằng chứng | PR |
|---|---|---|
| Thêm, sửa, khóa, đặt lại mật khẩu | `TestCreateStaffCanLogin`, `TestResetPasswordRevokesSessions`, `create-form`, `password` và `lock.test.tsx` của nhân viên | #7, #11 |
| Quản lý danh mục, món, size, giá, tùy chọn | `TestCreateProductWithVariants`, `product-form.test.tsx`, `group-form.test.tsx` | #8, #9 |
| Barista tắt, mở món hết hàng nhưng không đổi được giá | `TestBaristaTogglesSoldOut`, `access.test.tsx`, foundation | #8, #9 |
| Tiền là số nguyên VND | `money.test.ts`, `TestValidationUsesContract`, foundation | #5, #9 |
| Chỉ ngừng dùng, không xóa | `TestRemovedVariantIsDeactivated`, `TestMenuHidesInactive`; hợp đồng API không có `DELETE` | #2, #8 |
| Tên gõ tổ hợp và dựng sẵn là một | `TestNameKey` | #8 |
| Hai người cùng sửa thì không ghi đè im lặng | `TestUpdateProductVersionConflict`, `saving.test.tsx` | #8, #9 |

### Khung desktop (mục 5)

| Yêu cầu | Bằng chứng | PR |
|---|---|---|
| Tiếng Việt, dùng được ở 1280×800, vùng bấm từ 44 | `inspect` trong mọi file của `frontend/e2e/`; axe trong mọi test màn hình | #4, #9, #11 |
| Tương phản sáng và tối | `design.test.ts`, và axe trong `frontend/e2e/` | #4 |
| Luôn hiện trạng thái kết nối | `shell.test.tsx`, `TestStartChecksAgain`, foundation | #4 |
| Hết phiên thì giữ nội dung đang nhập | `login.test.tsx`; `saving.test.tsx` (món), `create-form.test.tsx` (nhân viên) | #9, #11 |
| Bấm Lưu nhiều lần chỉ gửi một lần | `saving.test.tsx`, `create-form.test.tsx` | #9, #11 |
| Yêu cầu cập nhật khi app quá cũ | `login.test.tsx`, `shell.test.tsx` | #4 |

### Dữ liệu và nhật ký (mục 6.6, 8)

| Yêu cầu | Bằng chứng | PR |
|---|---|---|
| Ghi người, lúc, trước và sau cho giá và nhân viên | `TestStaffChangesAudited`, `TestChangesAudited`, foundation | #7, #8 |
| Nhật ký chỉ ghi thêm | `TestAuditIsAppendOnly`, foundation | #3 |
| Migration từ database trống và từ bản trước | `TestMigrateFromEmpty`; job `migrations` chạy bản server trước trên schema mới | #3, #5 |
| Giờ lưu UTC | `TestTimesAreUTC` | #5 |

### CI, triển khai và sao lưu (mục 9, 12, 14)

| Yêu cầu | Bằng chứng | PR |
|---|---|---|
| CI chỉ chạy phần bị ảnh hưởng; `ci-ok` là điều kiện merge | `changed-parts_test.sh`; ruleset của `main` đang bật, bắt buộc PR và `ci-ok` | #1 |
| Hợp đồng API: hợp lệ, không phá vỡ, code sinh ra khớp | `TestSpecIsValid`, job `api-breaking`, `make check` | #2 |
| Desktop build được cho macOS, Windows, Linux | Job `desktop-build`, đủ 6 tổ hợp | #1 |
| Chỉ Caddy mở cổng; PostgreSQL không ra Internet | `deploy_test.sh`, phần `deploy` | #6 |
| Bản lỗi thì tự quay lại bản trước | `deploy_test.sh`: `/readyz` lỗi thì quay lại, bản trước vẫn phục vụ | #6 |
| Sao lưu mã hóa, giữ 30 ngày, khôi phục được | `deploy_test.sh`, phần `backup`, `restore`, `s3` (kho S3 giả lập) | #6 |
| `/healthz`, `/readyz`, log JSON có mã yêu cầu | `TestReadyzFailsWithoutDatabase`, `TestSecretsNotLogged` | #5 |
| Tài liệu triển khai, quay lại, khôi phục | [deploy.md](../runbooks/deploy.md), [restore.md](../runbooks/restore.md) | #6 |

Phần của spec cố ý để lại bước sau được liệt kê ở cuối kế hoạch.

## 4. Diễn tập trên GitHub và staging

Đã làm ngày 2026-12-27:

| Việc | Kết quả |
|---|---|
| PR có test lỗi | [PR #15](https://github.com/lehieu2003/coffee-pos/pull/15): `desktop` và `ci-ok` đỏ, GitHub báo `BLOCKED` cả khi PR không còn là bản nháp. Đã đóng, không merge |
| Merge PR tốt thì có image mới | Sau khi merge PR #12, [lượt Staging đầu tiên](https://github.com/lehieu2003/coffee-pos/actions/runs/52047839429) đẩy image `amd64` và `arm64` lên GHCR trong 1 phút 32 giây; đọc được image mà không đăng nhập |
| Quét image | Trivy: không có lỗ hổng HIGH, CRITICAL đã có bản vá, ở cả hai kiến trúc |
| `govulncheck`, quét bí mật | Đạt cho `api`, `server`, `desktop` và toàn bộ lịch sử của `main` |
| Chưa bật staging | Job `deploy` bị bỏ qua, tóm tắt nói rõ lý do |

Đang chờ VPS và tên miền, theo [staging-setup.md](../runbooks/staging-setup.md):

- [ ] Bản mới tự lên staging
- [ ] Bản lỗi có chủ đích trên staging tự quay lại bản trước

## 5. Chưa kiểm tra được

| Phần | Đã có | Còn thiếu |
|---|---|---|
| Windows và Linux | Build được; cửa sổ thật được test trên máy Windows của CI | Chưa mở app trên máy Windows hay Linux thật |
| Kho khóa | Keychain của macOS chạy thật | Credential Manager của Windows, Secret Service của Linux; hộp hỏi quyền của macOS |
| Trình đọc màn hình | Test kiểm tra mọi vùng bấm có tên, và axe | Chưa nghe thử bằng VoiceOver, NVDA hay Orca |
| Bộ gõ tiếng Việt | Test đưa chữ có dấu vào thẳng ô | Chưa gõ bằng Telex, VNI hay Unikey thật |
| Chuột, bàn phím và màn cảm ứng | Sự kiện giả lập | Chưa có người bấm hết các bước ở mục 1, chưa thử màn cảm ứng |
| VPS, tên miền, TLS | Compose và script chạy trên Docker cục bộ, chỉ HTTP | Chưa xin chứng chỉ thật, chưa triển khai qua SSH |
| Sao lưu | Kho S3 giả lập | Chưa gửi đến kho S3 thật, chưa chạy lịch hằng đêm |

## 6. Lỗi và hạn chế đã biết

- **Màn đang mở mà không ai bấm:** người vừa bị khóa hoặc mất vai trò vẫn thấy nội dung cũ cho đến lần gọi server kế tiếp. Server từ chối mọi yêu cầu của họ ngay lập tức.
- **Người bị khóa** chỉ thấy "Phiên đăng nhập đã hết hạn", rồi "Tên đăng nhập hoặc mật khẩu không đúng". Server cố ý không nói tài khoản đang bị khóa, để không lộ tên đăng nhập nào có thật.

## 7. Chạy lại

```sh
make check                                                    # mọi kiểm tra của CI, trừ các lệnh dưới
make e2e                                                      # giao diện với server thật, cần Docker
make e2e ARGS="foundation --repeat-each 10"                   # chỉ foundation, 10 lần liên tiếp
make e2e ARGS=foundation E2E_SCREENSHOTS=/thư/mục/đã/có        # lưu ảnh từng màn, sáng và tối
make test-window                                              # cửa sổ thật của hệ điều hành
```

Ảnh chụp không nằm trong repo; lệnh cuối tạo lại chúng.
