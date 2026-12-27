# Khôi phục database

Cần có: bản sao lưu `coffee-pos-<môi trường>-<giờ UTC>.dump.age`, file khóa giải mã của `age`, và quyền SSH của quản trị viên. Khóa SSH của CD không chạy được script này.

## Khôi phục

Làm trên máy của người giữ khóa, để khóa không nằm trên VPS. Để file khóa và bản sao lưu trong một thư mục riêng, **không bao giờ trong thư mục repo**: repo công khai, chỉ một lần `git add` nhầm là lộ.

```sh
mkdir -p ~/coffee-pos-khoa && chmod 700 ~/coffee-pos-khoa
```

1. Tải bản sao lưu từ kho về `~/coffee-pos-khoa/`, và chép file khóa vào đó. Chọn bản mới nhất trước lúc xảy ra sự cố, không chọn bản có đuôi `-empty`.
2. Giải mã và chuyển thẳng qua SSH:

   ```sh
   age -d -i ~/coffee-pos-khoa/coffee-pos-backup.txt ~/coffee-pos-khoa/coffee-pos-staging-<giờ>.dump.age |
     ssh <quản trị>@<máy chủ> 'COFFEE_ENV=staging /opt/coffee-pos/bin/restore.sh -'
   ```

3. Nếu database đang có dữ liệu, script từ chối và thoát 1. Khi chắc chắn muốn thay, thêm cờ `--confirm-overwrite` trước dấu `-`. **Mọi thay đổi sau thời điểm sao lưu sẽ không còn trong hệ thống.**
4. Đăng nhập thử, xem danh sách nhân viên và menu.

Script kiểm tra bản sao lưu, khôi phục vào một database tạm, chạy migration, rồi mới dừng server và đổi tên. Bản sao lưu hỏng không đụng đến dữ liệu đang có.

Nếu SSH rớt trước khi server dừng, script có thể dừng theo; dữ liệu cũ còn nguyên, chỉ cần chạy lại. Nếu SSH rớt sau khi server đã dừng, script vẫn chạy đến cùng. Kết nối lại và đọc `/opt/coffee-pos/staging/restore.log`; dòng cuối là `Đã khôi phục` thì đã xong. Nếu script bị `kill -9` hoặc máy mất điện, triển khai lại image trong `current` theo [deploy.md](deploy.md#khi-server-không-lên): lệnh đó bật lại server, xóa bản dump chưa mã hóa và database tạm `coffee_restore` còn sót.

| Mã thoát | Ý nghĩa |
|---|---|
| 0 | Đã khôi phục, server sẵn sàng (nếu đã từng triển khai) |
| 1 | Thất bại. Nếu thông báo là "đã khôi phục nhưng server không sẵn sàng" thì dữ liệu đã đổi; còn lại thì dữ liệu cũ vẫn nguyên |
| 2 | Tham số hoặc cấu hình sai |

## Lấy lại database cũ

Database bị thay được giữ với tên `coffee_before_<giờ UTC>`. Muốn dùng lại nó:

```sh
docker stop coffee-pos-staging-server-1
docker exec coffee-pos-staging-postgres-1 psql -U coffee -d postgres \
  -c 'ALTER DATABASE coffee RENAME TO coffee_bad; ALTER DATABASE coffee_before_<giờ> RENAME TO coffee'
docker start coffee-pos-staging-server-1
```

Khi đã chắc chắn không cần nữa thì xóa để lấy lại dung lượng. Lệnh này không hoàn tác được:

```sh
docker exec coffee-pos-staging-postgres-1 psql -U coffee -d postgres -c 'DROP DATABASE coffee_before_<giờ>'
```

## Mất cả máy chủ

Cần những thứ đã cất ngoài VPS: khóa giải mã, khóa truy cập kho S3, và digest đang chạy trước sự cố (có trong lịch sử chạy CD).

1. Cài máy mới theo [deploy.md](deploy.md#cài-đặt-lần-đầu), chỉ từ bước 1 đến bước 6. Ở bước 4 dùng lại khóa cũ, không tạo khóa mới. **Chưa triển khai và chưa tạo quản lý**, vì khi đó database đã có bảng và `restore.sh` sẽ từ chối.
2. Khôi phục như trên. Lúc này chưa có image nào nên script chỉ khôi phục dữ liệu.
3. Triển khai image đang dùng trước sự cố, với digest đã cất.
4. Đăng nhập bằng tài khoản cũ để kiểm tra. Chạy `backup.sh`, rồi đặt lại lịch sao lưu.

## Thử khôi phục định kỳ

Mỗi quý, và sau khi cài đặt, đổi khóa hoặc đổi kho lưu trữ, khôi phục bản mới nhất vào một môi trường tạm trên máy của người giữ khóa. Việc này không đụng đến staging hay production.

Cần Docker đang chạy, bản clone của repo ở `~/coffee-pos`, còn file khóa và bản sao lưu ở `~/coffee-pos-khoa/` như [mục đầu](#khôi-phục). Chưa có bản clone thì chạy `git clone https://github.com/lehieu2003/coffee-pos.git ~/coffee-pos`.

```sh
cd ~/coffee-pos
export COFFEE_ENV=drill COFFEE_ROOT="$HOME/coffee-pos-drill"
mkdir -p "$COFFEE_ROOT/drill"
printf '%s\n' SITE_ADDRESS=:80 POSTGRES_PASSWORD=drill BIND_ADDRESS=127.0.0.1 HTTP_PORT=18080 HTTPS_PORT=18443 >"$COFFEE_ROOT/drill/env"
chmod 600 "$COFFEE_ROOT/drill/env"
deploy/bin/restore.sh --identity ~/coffee-pos-khoa/coffee-pos-backup.txt ~/coffee-pos-khoa/coffee-pos-staging-<giờ>.dump.age
docker exec coffee-pos-drill-postgres-1 psql -U coffee -c 'SELECT (SELECT count(*) FROM users) AS nhan_vien, (SELECT count(*) FROM products) AS mon'
```

So số nhân viên và món với hệ thống thật, ghi lại ngày thử và thời gian khôi phục. Xong thì xóa container, volume, mạng, thư mục tạm và bản sao lưu đã tải:

```sh
cd ~/coffee-pos
SERVER_IMAGE=none docker compose -p coffee-pos-drill --env-file "$HOME/coffee-pos-drill/drill/env" -f deploy/compose.yaml down -v
rm -r "$HOME/coffee-pos-drill"
rm ~/coffee-pos-khoa/*.dump.age
unset COFFEE_ENV COFFEE_ROOT
```
