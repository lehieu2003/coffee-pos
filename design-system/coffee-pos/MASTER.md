# Hệ thiết kế Coffee POS

Nguồn chuẩn cho mọi giao diện của app desktop. File `pages/<màn>.md`, nếu có, ghi đè lên file này cho riêng màn đó.
Dựng từ skill `ui-ux-pro-max` (github.com/nextlevelbuilder/ui-ux-pro-max-skill, commit 6ee57c6; Minimalism, bảng màu Bakery/Cafe, density 7, motion 2), chỉnh cho app MyGo.

Giao diện là React trong `desktop/frontend/`: màu, cỡ chữ và khoảng cách là biến CSS trong `src/styles.css`, thành phần nằm trong `src/shared/ui/`.

**Bắt buộc:** task nào đụng đến giao diện phải nạp skill `ui-ux-pro-max`, đọc file này trước khi viết code, và đi hết danh sách ở mục 8 trước khi mở PR.

Không dùng từ kết quả của skill: bố cục landing page, nền đen nút đỏ (đỏ dành cho việc nguy hiểm), Playfair Display và Karla (dùng Be Vietnam Pro để đọc tốt tiếng Việt), GSAP và các quy tắc chỉ dành cho trang web công khai.

## 1. Nguyên tắc

1. Người dùng đang đứng, vội, và dùng một tay. Việc hay làm phải xong trong ít lần chạm nhất.
2. Mỗi màn có đúng một nút chính. Nút khác dùng kiểu phụ. Khung chi tiết đang mở thì nút chính là "Lưu", và nút ở đầu màn hình chuyển sang kiểu phụ.
3. Màu nhấn chỉ dành cho nút chính, mục đang chọn và focus. Không tô màu để trang trí. Ngoại lệ: `Switch` dùng màu nhấn khi đang bật, vì bật cũng là "đang chọn"; hình công tắc vẫn đổi chỗ nên không chỉ dựa vào màu.
4. Trạng thái luôn có chữ hoặc biểu tượng, không chỉ dựa vào màu.
5. Không viết câu giải thích giao diện. Nhãn phải tự rõ.

## 2. Màu

Biến `--color-*` trong `styles.css`, dùng qua lớp như `bg-accent`, `text-muted`, `border-field`; màu mặc định của Tailwind đã bị bỏ. Màu theo cài đặt sáng tối của máy. Các màn không tự viết mã hex.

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
| Viền ô nhập (`field`) | `#71717A` | `#8E8E98` |
| Nền mục đang chọn (`accent-tint`) | `#F0E4DC` | `#453A33` |
| Nền nhạt thành công | `#DCFCE7` | `#14361F` |
| Nền nhạt cảnh báo | `#FEF3C7` | `#45300A` |
| Nền nhạt nguy hiểm | `#FEE2E2` | `#4C1D1D` |

Viền focus là màu nhấn đặc, vì bản mờ không đủ tương phản. `src/design.test.ts` đo mọi cặp màu; thêm màu thì thêm cặp vào đó. Chữ có độ mờ thì đo trên màu đã trộn với nền. Chữ thường cần tương phản ít nhất 4.5:1; chữ lớn, biểu tượng và viền của ô nhập ít nhất 3:1, đo ở cả hai chế độ.

Nội dung chính (`main`) chỉ có viền focus khi người dùng đang đi lại bằng bàn phím, do `shared/ui/keyboard.ts` theo dõi: focus về đó sau khi đăng nhập hay đóng hộp thoại mà vẽ viền quanh cả màn thì trông như lỗi. Mọi phần khác giữ viền mặc định.

## 3. Chữ

Font Be Vietnam Pro 400, 500, 600 và 700, nhúng trong app. Lớp: `text-title`, `text-heading`, `text-body`, `text-small`, `text-total`.

| Dùng cho | Cỡ | Độ đậm |
|---|---|---|
| Tiêu đề màn hình | 24 | Bold |
| Tiêu đề hộp thoại, nhóm | 18 | Semibold |
| Nội dung, nút, ô nhập, bảng | 16 | Regular; nút và tên món Semibold |
| Chữ phụ | 14 | Regular |
| Tổng tiền | 28 | Bold |

Không dùng chữ nhỏ hơn 14. Tiền căn phải, chữ số cùng độ rộng, dạng `35.000đ`. Be Vietnam Pro không có chữ số cùng độ rộng, nên cột số và tiền dùng lớp `digits`, lấy chữ số của font hệ thống. Tên dài thì xuống dòng; chỉ cắt bằng dấu ba chấm khi vẫn xem được đủ ở nơi khác.

## 4. Khoảng cách và kích thước

- Trong lớp Tailwind, số là pixel: `p-12` là 12px, `min-h-44` là 44px. Chỉ dùng được bậc có trong `styles.css`, không viết `p-[13px]`.
- Bậc: 4, 8, 12, 16, 24, 32. Lề màn hình 24, khoảng giữa các nhóm 24, trong nhóm 12.
- Vùng bấm cao tối thiểu 44, cách nhau ít nhất 8. Nút thu tiền, ô món và nút của màn pha chế cao tối thiểu 56.
- Chữ 200% không được tràn khỏi nút: nút `wide` xuống dòng, nút khác giữ một dòng.
- Bo góc: 6 cho nút và ô nhập, 12 cho thẻ và hộp thoại. Không đổ bóng, trừ lớp nổi.
- Không lồng thẻ trong thẻ. Phân nhóm bằng khoảng trắng hoặc một đường kẻ.

## 5. Bố cục

- Thanh bên trái 220: biểu tượng kèm chữ, mục đang chọn rõ; trạng thái kết nối, tên người dùng và "Đăng xuất" ở dưới cùng, tách khỏi điều hướng.
- Thứ tự màn ở thanh bên là `order` trong `screen.tsx`. Màn đầu tiên mà người dùng có quyền được mở sẵn:

  | Màn | Thư mục | `order` |
  |---|---|---|
  | Bán hàng | `sales` | 10 |
  | Đơn hàng | `orders` | 20 |
  | Ca và két tiền | `shift` | 30 |
  | Menu | `menu` | 40 |
  | Nhân viên | `staff` | 50 |
  | Cài đặt | `settings` | 60 |
- Đầu màn hình: tiêu đề bên trái, nút chính bên phải. Tìm kiếm và bộ lọc ở hàng dưới.
- Màn quản lý (nhân viên, menu, khách hàng, kho) theo mẫu App Shell của skill: thanh bên → tìm kiếm và bộ lọc → bảng → khung chi tiết bên phải để xem và sửa mà vẫn thấy danh sách. Viền mảnh, nền trung tính, nhãn trạng thái rõ. Chỉ hiện dải số liệu khi con số giúp ra quyết định.
- Màn thu ngân (`features/sales`): món bên trái, đơn bên phải, tổng và nút thu tiền cố định ở cuối đơn. Màn này không có hàng tiêu đề, chỉ có `h1` cho trình đọc màn hình, để dành chỗ cho món; lề là 16. Cột đơn rộng 320 (`w-order`), từ 1000 trở lên thì bằng khung chi tiết. Khung chọn món và đơn lưu chờ che đúng cột đó, nên ô món không đổi chỗ. Màn pha chế: thẻ đơn xếp theo thứ tự chờ.
- Mỗi vùng nội dung chỉ cuộn dọc. Không cuộn ngang ở 1280×800 và 1024×720. Nút lưu của form dài luôn nhìn thấy.
- Biểu tượng: một bộ SVG nét đều (Phosphor, Regular, 20). Không dùng emoji. Nút chỉ có biểu tượng phải có nhãn cho trình đọc màn hình.

## 6. Thành phần

- **Ô món:** chạm một lần là vào đơn. Chỉ món có nhiều size hoặc có nhóm bắt buộc mới mở khung chọn; tùy chọn không bắt buộc thì thêm sau, bằng cách bấm vào dòng của đơn. Số lượng trong đơn nằm ở góc, ngoài dòng chữ, để ô không đổi cỡ dưới ngón tay. Món hết hàng vẫn hiện nhưng khóa. Cả lưới là một điểm dừng Tab; mũi tên, Home và End đi giữa các món còn bán. Nút trong lưới nằm trong một ô `flex` riêng: WebKit không tính lại chiều cao của nút nằm thẳng trong lưới khi cột đổi bề rộng, nên chữ bị cắt, và chỉ cửa sổ thật mới cho thấy lỗi này.
- **Danh mục và tùy chọn:** hàng nút xuống dòng, không cuộn ngang. Nút đang chọn có nền `accent-tint`, viền nhấn và `aria-pressed`.
- **Khung chọn món:** đóng thì không hỏi về nội dung chưa lưu, vì chỉ mất vài lần chạm. Thiếu phần bắt buộc thì nói tên phần đó và đưa focus đến; chọn quá số vừa bị giảm thì nói "Chỉ chọn tối đa …". Đang sửa một dòng mà chạm thêm chính món đó thì số lượng trong khung tăng theo.
- **Đơn:** món vừa hết hàng hay ngừng bán được báo ngay trên dòng của nó, không bao giờ tự bị bỏ. Tổng chỉ lấy từ `quoteOrder`: đơn đổi thì tổng cũ biến mất ngay, và chỗ của nó giữ nguyên để các dòng không nhảy. Món không bán được hay giá vừa đổi còn được nêu tên ngay trên tổng, vì dòng của nó có thể bị cuộn khuất; bấm thì đến dòng đó.
- **Bấm dồn và hoàn tác:** nút "−" bấm liên tiếp dừng ở 1; bỏ món cần một lần bấm riêng, sau khi ngừng tay nửa giây. Dòng vừa bỏ để lại chỗ của nó với nút "Hoàn tác", nên dòng kế không trượt vào dưới ngón tay; chỗ đó tự hết sau 8 giây, trừ khi đang giữ focus. Khung vừa đóng để lộ nút khác thì lần bấm trong nửa giây đầu bị bỏ qua (`useRepeatGuard`).
- **Nút khóa:** nút chính bị khóa vì điều người dùng không tự thấy thì lý do nằm ngay trên nút, mỗi lúc một lý do. Lý do tự hết sau giây lát dùng màu chữ phụ, không dùng màu cảnh báo.
- **Phím tắt:** `/` vào ô tìm món, `F9` thu tiền; ghi ngay trên ô và nút. `/` chọn sẵn chữ cũ. Mã tắt nhận cả chữ mà bộ gõ Telex đã đổi (`cpdd` thành `cpđ`). Không chạy khi hộp thoại đang mở.
- **Lối sang màn khác:** `useOpenScreen` của `platform/`. Nút chỉ hiện khi app có màn đó và người dùng có quyền.
- **Giờ:** `formatTime`, dạng `09:05`; khác hôm nay thì thêm ngày, `23:59 27/12`.
- **Bảng:** hàng cao tối thiểu 48, cả hàng bấm được khi có thao tác chính, tiêu đề cột cố định. Dưới 1024 thì bỏ cột phụ, không thu nhỏ chữ. Dùng `Table`: cả bảng là một điểm dừng Tab, mũi tên đổi hàng, Enter vào khung chi tiết. Bảng chỉ để xem thì hàng không nhận focus.
- **Form:** nhãn luôn nằm trên ô. Kiểm tra khi rời ô hoặc khi lưu, không báo lỗi lúc đang gõ. Lỗi nằm ngay dưới ô và nói cách sửa. Lưu bị lỗi thì đưa focus đến ô sai đầu tiên. Sửa ô thì xóa lỗi của ô đó. Lỗi không thuộc ô nào nằm trong `failure` của `FormFrame`, ngay trên hàng nút, để luôn thấy. Nút cuối form là "Hủy" bên trái, "Lưu" bên phải. Lưu xong thì đóng form. Enter trong ô một dòng là "Lưu". Không sửa gì thì "Lưu" chỉ đóng form, không gửi. Ô nhận focus thì nhãn của nó cũng phải nhìn thấy; `Field` tự cuộn. Khung hẹp hoặc chữ rất to thì cả khung cuộn, kể cả hàng nút.
- **Khung chi tiết:** `Detail`; có form thì `FormFrame`, đã có sẵn "Hủy", "Lưu", chỗ báo lỗi và khóa khi đang gửi. Esc là "Đóng", hỏi trước khi có nội dung chưa lưu. Danh sách chọn hoặc hộp thoại đang mở thì Esc chỉ đóng thứ đó.
- **Phím đang giữ:** không được kích hoạt nút vừa nhận focus. Nút có sẵn tự lo; ô một dòng mà Enter là "Lưu" và bảng mà Enter mở hàng thì gọi `ignoreHeld`.
- **Tìm kiếm:** `Search`, có chữ gợi ý trong ô. Tìm theo từng từ, không kể dấu và thứ tự, bằng `matches`. Esc xóa ô tìm.
- **Giá tiền:** đọc bằng `parseMoney`, rời ô thì viết lại thành `35.000`. Giá từ 1đ đến 999đ bị chặn vì gần như luôn là gõ thiếu ba số 0; 0đ thì được.
- **Cách gọi:** món, size và danh mục là "Ngừng bán"; nhóm và tùy chọn là "Ngừng dùng".
- **Hộp thoại:** chỉ cho việc ngắn hoặc xác nhận. Có nút hủy và phím Esc. Focus vào ô đầu tiên khi mở và về nút đã mở khi đóng. Riêng hộp đăng nhập lại không đóng được bằng Esc: đăng nhập, hoặc bấm "Đăng xuất". Nó tự hiện, nên đang gõ dở thì chờ ngừng gõ một giây mới đưa focus vào ô mật khẩu. Nút này là nút phụ và luôn có, để người bị khóa hoặc người khác thoát ra được.
- **Hộp xác nhận:** `Confirm`. Tiêu đề là câu hỏi có tên đối tượng; người thì kèm tên đăng nhập vì có thể trùng tên ("Khóa tài khoản Lan (lan1)?"), nội dung nói điều sẽ xảy ra. Có "Hủy" và một nút hành động; Esc là "Hủy". Đang gửi thì cả hai nút khóa và Esc không đóng. Lỗi hiện trong hộp.
- **Nội dung chưa lưu:** mọi lối rời đi đều hỏi trước: đóng form, chọn mục khác, đổi màn, đăng xuất, đóng cửa sổ, thoát app. Màn hình dùng `useUnsaved`, không tự dựng hộp hỏi. Tiêu đề có tên đối tượng ("Bỏ thay đổi của Bạc xỉu?"), nút là "Bỏ thay đổi". Hộp đăng nhập lại không hỏi thêm, nên ghi sẵn cạnh "Đăng xuất" là nội dung sẽ mất.
- **Việc nguy hiểm:** mở bằng `DangerOutline` (chữ và viền màu nguy hiểm, nền trong suốt), cách xa nút chính, rồi hỏi lại bằng `Confirm` với `dangerous`. Việc ngược lại, như mở khóa, cũng hỏi nhưng không có `dangerous`. Xong thì focus về hàng trong bảng, không về nút vừa đổi thành việc ngược lại. Focus nằm sẵn ở "Hủy". Nút nền đặc màu nguy hiểm chỉ có trong hộp đó và ghi đúng việc ("Khóa tài khoản", không phải "OK").
- **Nhãn trạng thái:** chữ kèm nền nhạt, không giống nút bấm. Thiếu chỗ thì xuống dòng.
- **Thông báo ngắn:** `toast()`, hiện ở giữa mép trên; khung chi tiết đang mở thì hiện ở đầu khung đó, bên trái "Đóng", để không che nút thêm. Mép dưới có "Lưu" và "Thử lại" nên không đặt ở đó. Lời báo lỗi có nền đặc màu nguy hiểm và chữ `on-danger`; loại còn lại dùng nền `inverse`. Dòng phụ cùng màu với dòng đầu, chỉ khác độ đậm, không làm mờ.
- **Mật khẩu:** có nút hiện/ẩn, dán được.
- **Ô đánh dấu:** `Checkbox`, có thể kèm một câu mô tả dưới nhãn. Dùng cho lựa chọn chỉ có hiệu lực khi lưu; đổi là có hiệu lực ngay thì dùng `Switch`.
- **Ô nhiều dòng:** `TextArea`. Enter là xuống dòng, không phải "Lưu".
- **Quy tắc của ô:** `hint` của `Field` khi người dùng cần biết trước khi gõ, như độ dài mật khẩu. Nó luôn hiện, và lỗi nằm dưới nó.
- **Tab trong màn:** `Tabs` và `TabPanel`. Mũi tên đi giữa các tab, Enter mới mở.
- **Nhiều nút cùng chữ:** truyền `name` là tên đầy đủ, như "Bỏ size M", để trình đọc màn hình phân biệt được.
- **Chênh lệch tiền:** luôn bằng chữ, "Thiếu 20.000đ", "Thừa 5.000đ" hoặc "Khớp"; màu chỉ đi kèm. Trước khi ghi lần đếm, không chỗ nào nói hoặc cộng ra số đáng có, kể cả khi đếm lại.
- **Lần gửi chưa rõ kết quả:** một `Notice` nói đúng việc và số tiền đã gửi, "Gửi lại" là nút chính duy nhất, và các việc ghi khác của màn đó ẩn đi đến khi biết kết quả. Lối bỏ lần gửi chỉ hiện khi gửi lại không giúp được nữa.
- **Lời báo đã xong:** việc làm cả màn đổi, như mở ca hay chốt ca, thì không cần `toast()`.
- **Vùng cuộn chỉ để đọc:** nhận focus (`tabIndex={0}`, có nhãn) để cuộn được bằng bàn phím.

Thành phần có sẵn trong `src/shared/ui/`, mỗi thành phần một file: `Page`, `Primary`, `Secondary`, `DangerOutline`, `IconButton`, `Field`, `Input` (`numeric` cho tiền và số), `TextArea`, `Password`, `Search`, `Select`, `Checkbox`, `Switch`, `Tabs`, `Table`, `Dialog`, `Confirm`, `Status`, `Notice`, `Empty`, `LoadError`, `Stale`, `Loading`, `Header`, `Detail`, `FormFrame`, `Buttons`, `toast`, `ErrorBoundary`. `Danger` chỉ dành cho `Confirm`. Biểu tượng lấy từ `@phosphor-icons/react`, từng cái một, như `dist/csr/Users`.

Phần dùng chung của màn quản lý: trong `src/platform/` có `useList` (tải, tự tải lại, dữ liệu cũ), `usePanel` (khung đang mở, hỏi trước khi rời, chặn gửi hai lần); trong `src/shared/hooks/` có `useForm` (lỗi từng ô, focus ô sai đầu tiên), `useReturnFocus` (đưa focus về hàng sau khi đóng khung), `useRescueFocus` (đưa focus về nội dung chính khi phần đang giữ nó biến mất).

## 7. Trạng thái và chuyển động

Mỗi màn phải có đủ: đang tải, trống, lỗi, mất mạng, bình thường.

- Bấm nút phải thấy phản hồi trong 100 ms. Đang gửi thì khóa nút và đổi chữ ("Đang lưu…"), giữ nguyên bề rộng nút.
- Đang tải: giữ chỗ cho nội dung để màn không nhảy; chỉ hiện sau 300 ms.
- Trống: một câu và một nút, như "Chưa có nhân viên" cùng "Thêm nhân viên".
- Mất mạng: báo ở chỗ giữ sẵn (dưới thanh bên, hoặc dưới nút đăng nhập), không chèn dải báo làm xô nội dung.
- Lỗi tải: nói lý do và có "Thử lại". Dữ liệu cũ đã có thì giữ lại.
- Thành công: thông báo ngắn 3–5 giây, không lấy focus. Lỗi của việc không có form, như công tắc "Hết hàng", hiện 8 giây; lời báo có dòng phụ cũng vậy, vì dài hơn.
- Danh sách có thể đã cũ: `Stale` ngay dưới danh sách ("Chưa tải lại được danh sách. Thông tin có thể đã cũ." kèm "Thử lại"), và tự tải lại. Tự tải lại không được khóa nút hay làm mất focus.
- Chưa rõ đã ghi hay chưa: nói đúng như vậy và nói cách làm tiếp, không nói "không lưu được". Lần tải lại cho thấy đã xong thì báo đã xong.
- Mất quyền khi màn đang mở: màn tự đóng và nói vì sao. Chỉ mất quyền sửa thì form đóng, màn còn lại, và focus về nội dung chính.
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
