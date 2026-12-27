# Hệ thiết kế Coffee POS

Nguồn chuẩn cho mọi giao diện của app desktop. File `pages/<màn>.md`, nếu có, ghi đè lên file này cho riêng màn đó.
Dựng từ skill `ui-ux-pro-max` (github.com/nextlevelbuilder/ui-ux-pro-max-skill, commit 6ee57c6; Minimalism, bảng màu Bakery/Cafe, density 7, motion 2), chỉnh cho app MyGo.

Giao diện là React trong `desktop/frontend/`: màu, cỡ chữ và khoảng cách là biến CSS trong `src/styles.css`, thành phần nằm trong `src/components/`. Tên `look.X` trong file này là bản native cũ, chỉ còn đến Task 13 của bước 2; bản React cùng tên và cùng hành vi, trừ khi có ghi khác.

**Bắt buộc:** task nào đụng đến giao diện phải nạp skill `ui-ux-pro-max`, đọc file này trước khi viết code, và đi hết danh sách ở mục 8 trước khi mở PR.

Không dùng từ kết quả của skill: bố cục landing page, nền đen nút đỏ (đỏ dành cho việc nguy hiểm), Playfair Display và Karla (dùng Be Vietnam Pro để đọc tốt tiếng Việt), GSAP và các quy tắc chỉ dành cho trang web công khai.

## 1. Nguyên tắc

1. Người dùng đang đứng, vội, và dùng một tay. Việc hay làm phải xong trong ít lần chạm nhất.
2. Mỗi màn có đúng một nút chính. Nút khác dùng kiểu phụ. Khung chi tiết đang mở thì nút chính là "Lưu", và nút ở đầu màn hình chuyển sang kiểu phụ.
3. Màu nhấn chỉ dành cho nút chính, mục đang chọn và focus. Không tô màu để trang trí. Ngoại lệ: `look.Switch` dùng màu nhấn khi đang bật, vì bật cũng là "đang chọn"; hình công tắc vẫn đổi chỗ nên không chỉ dựa vào màu.
4. Trạng thái luôn có chữ hoặc biểu tượng, không chỉ dựa vào màu.
5. Không viết câu giải thích giao diện. Nhãn phải tự rõ.

## 2. Màu

Bản React: biến `--color-*` trong `styles.css`, dùng qua lớp như `bg-accent`, `text-muted`, `border-field`; màu mặc định của Tailwind đã bị bỏ. Màu theo cài đặt sáng tối của máy. Các màn không tự viết mã hex.

Bản native: khai báo trong package `look`. `look.Theme` đổi `s.Palette` của MyGo theo bảng này, nên màn hình dùng `s.Palette.Accent`, `s.Palette.Danger`...

| Vai trò | Sáng | Tối |
|---|---|---|
| Nền | `#FFFFFF` | `#18181B` |
| Bề mặt | `#F4F4F5` | `#27272A` |
| Đường kẻ | `#D9D9DE` | `#3F3F46` |
| Chữ chính | `#18181B` | `#F4F4F5` |
| Nhấn | `#8A4B2A` | `#E0A877` |
| Chữ trên màu nhấn | `#FFFFFF` | `#1C1917` |
| Thành công | `#166534` | `#86EFAC` |
| Cảnh báo, hết hàng | `#92400E` | `#FCD34D` |
| Nguy hiểm, lỗi | `#B91C1C` | `#FCA5A5` |
| Chữ phụ | `#52525B` | `#B8B8C0` |
| Viền ô nhập (`look.FieldBorder`) | `#71717A` | `#8E8E98` |
| Nền mục đang chọn (`look.AccentTint`) | `#F0E4DC` | `#453A33` |
| Nền nhạt thành công | `#DCFCE7` | `#14361F` |
| Nền nhạt cảnh báo | `#FEF3C7` | `#45300A` |
| Nền nhạt nguy hiểm | `#FEE2E2` | `#4C1D1D` |

Ở bản native, nền, bề mặt, đường kẻ và chữ chính lấy từ `s.Palette` của MyGo. Chữ phụ và viền ô nhập phải đổi vì bản gốc không đủ tương phản (chữ phụ 4.40 trên bề mặt sáng, viền ô nhập 2.86 trên bề mặt tối). Viền focus là màu nhấn đặc vì bản mờ của MyGo chỉ đạt 2.43. `src/design.test.ts` (và `look_test.go`) đo mọi cặp màu; thêm màu thì thêm cặp vào đó. Chữ có độ mờ thì đo trên màu đã trộn với nền. Chữ thường cần tương phản ít nhất 4.5:1; chữ lớn, biểu tượng và viền của ô nhập ít nhất 3:1, đo ở cả hai chế độ.

## 3. Chữ

Font Be Vietnam Pro 400, 500, 600 và 700, nhúng trong app. Lớp: `text-title`, `text-heading`, `text-body`, `text-small`, `text-total`.

| Dùng cho | Cỡ | Độ đậm |
|---|---|---|
| Tiêu đề màn hình | 24 | Bold |
| Tiêu đề hộp thoại, nhóm | 18 | Semibold |
| Nội dung, nút, ô nhập, bảng | 16 | Regular; nút và tên món Semibold |
| Chữ phụ | 14 | Regular |
| Tổng tiền | 28 | Bold |

Không dùng chữ nhỏ hơn 14. Tiền căn phải, chữ số cùng độ rộng, dạng `35.000đ`. Be Vietnam Pro không có chữ số cùng độ rộng, nên cột số và tiền dùng lớp `digits` (`look.Digits`), lấy chữ số của font hệ thống. Tên dài thì xuống dòng; chỉ cắt bằng dấu ba chấm khi vẫn xem được đủ ở nơi khác.

## 4. Khoảng cách và kích thước

- Trong lớp Tailwind, số là pixel: `p-12` là 12px, `min-h-44` là 44px. Chỉ dùng được bậc có trong `styles.css`, không viết `p-[13px]`.
- Bậc: 4, 8, 12, 16, 24, 32. Lề màn hình 24, khoảng giữa các nhóm 24, trong nhóm 12.
- Vùng bấm cao tối thiểu 44, cách nhau ít nhất 8. Nút thu tiền, ô món và nút của màn pha chế cao tối thiểu 56.
- Bo góc: 6 cho nút và ô nhập, 12 cho thẻ và hộp thoại. Không đổ bóng, trừ lớp nổi.
- Không lồng thẻ trong thẻ. Phân nhóm bằng khoảng trắng hoặc một đường kẻ.

## 5. Bố cục

- Thanh bên trái 220: biểu tượng kèm chữ, mục đang chọn rõ; trạng thái kết nối, tên người dùng và "Đăng xuất" ở dưới cùng, tách khỏi điều hướng.
- Thứ tự màn ở thanh bên là `order` trong `screen.tsx`. Màn đầu tiên mà người dùng có quyền được mở sẵn:

  | Màn | Thư mục | `order` |
  |---|---|---|
  | Bán hàng | `sell` | 10 |
  | Đơn hàng | `orders` | 20 |
  | Ca và két tiền | `shift` | 30 |
  | Menu | `menu` | 40 |
  | Nhân viên | `staff` | 50 |
  | Cài đặt | `settings` | 60 |
- Đầu màn hình: tiêu đề bên trái, nút chính bên phải. Tìm kiếm và bộ lọc ở hàng dưới.
- Màn quản lý (nhân viên, menu, khách hàng, kho) theo mẫu App Shell của skill: thanh bên → tìm kiếm và bộ lọc → bảng → khung chi tiết bên phải để xem và sửa mà vẫn thấy danh sách. Viền mảnh, nền trung tính, nhãn trạng thái rõ. Chỉ hiện dải số liệu khi con số giúp ra quyết định.
- Màn thu ngân: món bên trái, đơn bên phải, nút thu tiền cố định ở cuối đơn. Màn pha chế: thẻ đơn xếp theo thứ tự chờ.
- Mỗi vùng nội dung chỉ cuộn dọc. Không cuộn ngang ở 1280×800 và 1024×720. Nút lưu của form dài luôn nhìn thấy.
- Biểu tượng: một bộ SVG nét đều (Phosphor, Regular, 20). Không dùng emoji. Nút chỉ có biểu tượng phải có nhãn cho trình đọc màn hình.

## 6. Thành phần

- **Bảng:** hàng cao tối thiểu 48, cả hàng bấm được khi có thao tác chính, tiêu đề cột cố định. Dưới 1024 thì bỏ cột phụ, không thu nhỏ chữ. Bản native không cho sắp xếp bằng tiêu đề cột: MyGo khóa tiêu đề ở chiều cao 32, thấp hơn mức 44; cần sắp xếp thì đặt nút ở hàng bộ lọc.
- **Bản native, không dùng trực tiếp**, vì vùng bấm của chúng thấp hơn 44:

  | Của MyGo | Dùng thay |
  |---|---|
  | `ui.AlertDialog` | `look.Confirm` |
  | `ui.Select`, `ui.SelectNamed` | `look.Select` |
  | `ToastAction`, `Toast` có `Action` | `c.Toast` chỉ có chữ; cần nút thì đặt `look.Notice` và một nút trong màn hình |
  | `ui.MultiSelect`, `ui.Combobox` | `ui.SelectBaseMultiple`, `ui.ComboboxBase` với `look.Option` cho từng lựa chọn |
- **Form:** nhãn luôn nằm trên ô. Kiểm tra khi rời ô hoặc khi lưu, không báo lỗi lúc đang gõ. Lỗi nằm ngay dưới ô và nói cách sửa. Lưu bị lỗi thì đưa focus đến ô sai đầu tiên. Sửa ô thì xóa lỗi của ô đó. Lỗi không thuộc ô nào nằm trong `footer` của `look.Detail`, ngay trên `look.Buttons`, để luôn thấy. Nút cuối form là "Hủy" bên trái, "Lưu" bên phải. Lưu xong thì đóng form. Enter trong ô một dòng là "Lưu". Không sửa gì thì "Lưu" chỉ đóng form, không gửi. Ô nhận focus thì nhãn của nó cũng phải nhìn thấy; `look.Field` tự cuộn.
- **Khung chi tiết:** `look.Detail`. Esc là "Đóng", hỏi trước khi có nội dung chưa lưu. Danh sách chọn hoặc hộp thoại đang mở thì Esc chỉ đóng thứ đó.
- **Phím đang giữ:** không được kích hoạt nút vừa nhận focus. Nút có sẵn tự lo; ô một dòng mà Enter là "Lưu" và bảng mà Enter mở hàng thì gọi `ignoreHeld` (`look.IgnoreHeld`).
- **Tìm kiếm:** `Search` (`look.Search`), có chữ gợi ý trong ô. Tìm theo từng từ, không kể dấu và thứ tự, bằng `matches` (`search.Matches`). Esc xóa ô tìm.
- **Giá tiền:** đọc bằng `parseMoney` (`money.Parse`), rời ô thì viết lại thành `35.000`. Giá từ 1đ đến 999đ bị chặn vì gần như luôn là gõ thiếu ba số 0; 0đ thì được.
- **Cách gọi:** món, size và danh mục là "Ngừng bán"; nhóm và tùy chọn là "Ngừng dùng".
- **Hộp thoại:** chỉ cho việc ngắn hoặc xác nhận. Có nút hủy và phím Esc. Focus vào ô đầu tiên khi mở và về nút đã mở khi đóng. Riêng hộp đăng nhập lại không đóng được bằng Esc: đăng nhập, hoặc bấm "Đăng xuất". Nút này là nút phụ và luôn có, để người bị khóa hoặc người khác thoát ra được.
- **Hộp xác nhận:** `look.Confirm`. Tiêu đề là câu hỏi có tên đối tượng; người thì kèm tên đăng nhập vì có thể trùng tên ("Khóa tài khoản Lan (lan1)?"), nội dung nói điều sẽ xảy ra. Có "Hủy" và một nút hành động; Esc là "Hủy". Đang gửi thì cả hai nút khóa và Esc không đóng. Lỗi hiện trong hộp.
- **Nội dung chưa lưu:** mọi lối rời đi đều hỏi trước: đóng form, chọn mục khác, đổi màn, đăng xuất, đóng cửa sổ, thoát app. Màn hình dùng `useUnsaved` (`unsaved.Declare` và `unsaved.Ask`), không tự dựng hộp hỏi. Tiêu đề có tên đối tượng ("Bỏ thay đổi của Bạc xỉu?"), nút là "Bỏ thay đổi". Hộp đăng nhập lại không hỏi thêm, nên ghi sẵn cạnh "Đăng xuất" là nội dung sẽ mất.
- **Việc nguy hiểm:** mở bằng `look.DangerOutline` (chữ và viền màu nguy hiểm, nền trong suốt), cách xa nút chính, rồi hỏi lại bằng `look.Confirm` với `Dangerous`. Việc ngược lại, như mở khóa, cũng hỏi nhưng không có `Dangerous`. Xong thì focus về hàng trong bảng, không về nút vừa đổi thành việc ngược lại. Focus nằm sẵn ở "Hủy". Nút nền đặc màu nguy hiểm chỉ có trong hộp đó và ghi đúng việc ("Khóa tài khoản", không phải "OK").
- **Nhãn trạng thái:** chữ kèm nền nhạt, không giống nút bấm. Thiếu chỗ thì xuống dòng.
- **Thông báo ngắn:** `toast()` (`c.Toast`, `c.AddToast`), hiện ở giữa mép trên; khung chi tiết đang mở thì hiện ở đầu khung đó, bên trái "Đóng", để không che nút thêm. Mép dưới có "Lưu" và "Thử lại" nên không đặt ở đó. Lời báo lỗi có nền đặc màu nguy hiểm và chữ `look.OnDanger`; loại còn lại dùng màu đảo của `s.Palette`. Dòng phụ cùng màu với dòng đầu, chỉ khác độ đậm, không làm mờ. Chỗ đặt và kiểu nằm trong `look.Toasts`, do `shell` gọi.
- **Mật khẩu:** có nút hiện/ẩn, dán được.

Thành phần có sẵn trong `src/components/`: `Primary`, `Secondary`, `DangerOutline`, `IconButton`, `Field`, `Input`, `Password`, `Search`, `Select`, `Switch`, `Dialog`, `Confirm`, `Status`, `Notice`, `Empty`, `LoadError`, `Stale`, `Loading`, `Header`, `Detail`, `Buttons`, `toast`, `ErrorBoundary`. `Danger` chỉ dành cho `Confirm`. Biểu tượng lấy từ `@phosphor-icons/react`, từng cái một, như `dist/csr/Users`.

Thành phần trong `look`: `Primary`, `Secondary`, `DangerOutline`, `IconButton`, `Field`, `Password`, `Select`, `Switch`, `Confirm`, `Status`, `Notice`, `Header`, `Empty`, `LoadError`, `Stale`, `Loading`, `Detail`, `Buttons`, `Search`, `Toasts`, `IgnoreHeld`. Biểu tượng nằm trong package `icon`.

## 7. Trạng thái và chuyển động

Mỗi màn phải có đủ: đang tải, trống, lỗi, mất mạng, bình thường.

- Bấm nút phải thấy phản hồi trong 100 ms. Đang gửi thì khóa nút và đổi chữ ("Đang lưu…"), giữ nguyên bề rộng nút.
- Đang tải: giữ chỗ cho nội dung để màn không nhảy; chỉ hiện sau 300 ms.
- Trống: một câu và một nút, như "Chưa có nhân viên" cùng "Thêm nhân viên".
- Mất mạng: báo ở chỗ giữ sẵn (dưới thanh bên, hoặc dưới nút đăng nhập), không chèn dải báo làm xô nội dung.
- Lỗi tải: nói lý do và có "Thử lại". Dữ liệu cũ đã có thì giữ lại.
- Thành công: thông báo ngắn 3–5 giây, không lấy focus. Lỗi của việc không có form, như công tắc "Hết hàng", hiện 8 giây.
- Danh sách có thể đã cũ: `look.Stale` ngay dưới danh sách ("Chưa tải lại được danh sách. Thông tin có thể đã cũ." kèm "Thử lại"), và tự tải lại. Tự tải lại không được khóa nút hay làm mất focus.
- Chưa rõ đã ghi hay chưa: nói đúng như vậy và nói cách làm tiếp, không nói "không lưu được". Lần tải lại cho thấy đã xong thì báo đã xong.
- Mất quyền khi màn đang mở: màn tự đóng và nói vì sao.
- Chuyển động 120–200 ms, chỉ để cho biết cái gì vừa đổi. Tôn trọng cài đặt giảm chuyển động. Không bao giờ chặn thao tác để chờ hiệu ứng.

## 8. Kiểm tra trước khi mở PR

- [ ] Chụp 1280×800 và 1024×720, sáng và tối, đủ năm trạng thái của mục 7
- [ ] Tương phản đạt mục 2 ở cả hai chế độ
- [ ] Vùng bấm và khoảng cách đạt mục 4
- [ ] Dùng được hết bằng bàn phím; thứ tự Tab theo mắt nhìn; focus luôn thấy và không bị che
- [ ] Mọi ô, nút và biểu tượng có nhãn cho trình đọc màn hình
- [ ] Tên dài 100 ký tự và giá 100.000.000đ không vỡ bố cục
- [ ] Không có mã hex, cỡ chữ hay khoảng cách ngoài hệ này
- [ ] Mỗi màn chỉ có một nút chính, kể cả khi khung chi tiết đang mở
