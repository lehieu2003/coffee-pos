# Khôi phục database

Cần có: bản sao lưu `coffee-pos-<môi trường>-<giờ UTC>.dump.age`, file khóa giải mã của `age`, và quyền SSH của quản trị viên. Khóa SSH của CD không chạy được script này.

## Khôi phục

Làm trên máy của người giữ khóa, để khóa không nằm trên VPS.

1. Tải bản sao lưu từ kho về máy. Chọn bản mới nhất trước lúc xảy ra sự cố.
2. Giải mã và chuyển thẳng qua SSH:

   ```sh
   age -d -i coffee-pos-backup.txt coffee-pos-staging-<giờ>.dump.age |
     ssh <quản trị>@<máy chủ> 'COFFEE_ENV=staging /opt/coffee-pos/bin/restore.sh -'
   ```

3. Nếu database đang có dữ liệu, script từ chối và thoát 1. Khi chắc chắn muốn thay, thêm cờ `--confirm-overwrite` trước dấu `-`. **Mọi thay đổi sau thời điểm sao lưu sẽ không còn trong hệ thống.**
4. Đăng nhập thử, xem danh sách nhân viên và menu.

Script kiểm tra bản sao lưu, khôi phục vào một database tạm, chạy migration, rồi mới dừng server và đổi tên. Bản sao lưu hỏng không đụng đến dữ liệu đang có.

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

1. Cài máy mới theo [deploy.md](deploy.md), dùng lại khóa công khai cũ.
2. Khôi phục như trên. Lúc này chưa có image nào nên script chỉ khôi phục dữ liệu.
3. Triển khai image đang dùng trước sự cố. Digest có trong lịch sử chạy CD.

## Thử khôi phục định kỳ

Mỗi quý, và sau khi đổi khóa hoặc kho lưu trữ, khôi phục bản mới nhất vào một môi trường tạm trên máy của người giữ khóa. Việc này không đụng đến staging hay production.

```sh
export COFFEE_ENV=drill COFFEE_ROOT="$HOME/coffee-pos-drill"
mkdir -p "$COFFEE_ROOT/drill"
printf '%s\n' SITE_ADDRESS=:80 POSTGRES_PASSWORD=drill HTTP_PORT=127.0.0.1:18080 HTTPS_PORT=127.0.0.1:18443 >"$COFFEE_ROOT/drill/env"
deploy/bin/restore.sh --identity coffee-pos-backup.txt coffee-pos-staging-<giờ>.dump.age
docker exec coffee-pos-drill-postgres-1 psql -U coffee -c 'SELECT (SELECT count(*) FROM users) AS nhan_vien, (SELECT count(*) FROM products) AS mon'
```

So số nhân viên và món với hệ thống thật, ghi lại ngày thử và thời gian khôi phục. Xong thì xóa dữ liệu tạm:

```sh
docker ps -aq --filter label=com.docker.compose.project=coffee-pos-drill | xargs docker rm -f
docker volume rm coffee-pos-drill_postgres-data coffee-pos-drill_caddy-data coffee-pos-drill_caddy-config
```
