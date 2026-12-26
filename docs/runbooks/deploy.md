# Triển khai và sao lưu

Ví dụ dùng môi trường `staging`; thay bằng `production` khi cần.

## Trên máy chủ có gì

| Đường dẫn | Nội dung |
|---|---|
| `/opt/coffee-pos/{compose.yaml,Caddyfile,bin/}` | Chép từ thư mục `deploy/` của repo |
| `/opt/coffee-pos/staging/env` | Cấu hình và bí mật, quyền 600 |
| `/opt/coffee-pos/staging/current` | Image đang chạy, dạng `image@sha256:…` |
| `/opt/coffee-pos/staging/previous` | Image chạy trước đó |
| `/opt/coffee-pos/staging/deploy.log` | Chi tiết của các lượt triển khai |

Container, volume và mạng thuộc project Compose `coffee-pos-staging`. Đổi thư mục gốc bằng `COFFEE_ROOT`.

## Cài đặt lần đầu

1. Cài Docker Engine kèm Compose v2.24 trở lên, và `age` (`apt install age`).
2. Chép `deploy/compose.yaml`, `deploy/Caddyfile` và `deploy/bin/` vào `/opt/coffee-pos/`.
3. Trên máy của người giữ khóa, **không phải VPS**, chạy `age-keygen -o coffee-pos-backup.txt`. Cất file này ở hai nơi an toàn. Mất nó thì không đọc được bản sao lưu nào.
4. Chép `deploy/env.example` thành `/opt/coffee-pos/staging/env`, điền giá trị, rồi `chmod 600`. `BACKUP_AGE_RECIPIENT` là dòng `public key` mà `age-keygen` in ra.
5. Triển khai như bên dưới.
6. Tạo quản lý đầu tiên. Mật khẩu 10–128 ký tự, đọc từ stdin nên không nằm trong lịch sử lệnh:

   ```sh
   read -rs password
   printf '%s\n' "$password" | docker exec -i coffee-pos-staging-server-1 \
     /coffee-server create-manager --username <tên đăng nhập> --display-name "<tên hiển thị>"
   unset password
   ```

Script chạy bằng người dùng có quyền dùng Docker và sở hữu `/opt/coffee-pos/staging`. Quyền dùng Docker tương đương root trên máy đó.

## Triển khai

```sh
COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh ghcr.io/lehieu2003/coffee-pos-server@sha256:<digest>
```

Script tải image, sao lưu, chạy migration, đổi image rồi chờ `/readyz` tối đa 60 giây.

| Mã thoát | Ý nghĩa | Việc cần làm |
|---|---|---|
| 0 | Bản mới đã sẵn sàng | Không |
| 1 | Không triển khai được; bản trước vẫn phục vụ hoặc đã được đưa trở lại | Đọc `deploy.log` |
| 2 | Tham số hoặc cấu hình sai, chưa đổi gì | Sửa theo thông báo |
| 3 | Bản mới lỗi và bản trước cũng không sẵn sàng | Xử lý ngay, xem mục cuối |

CD gọi script này qua khóa SSH chỉ chạy được một lệnh. Trong `authorized_keys`, dấu nháy quanh `$SSH_ORIGINAL_COMMAND` là bắt buộc:

```text
restrict,command="COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh \"$SSH_ORIGINAL_COMMAND\"" ssh-ed25519 …
```

## Quay lại bản trước

Triển khai lại image trong file `previous`. Database không cần quay lại, vì migration luôn tương thích với bản liền trước.

```sh
COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh "$(cat /opt/coffee-pos/staging/previous)"
```

## Sao lưu hằng đêm

`deploy.sh` tự sao lưu trước mỗi migration. Lịch hằng đêm đặt trong crontab của cùng người dùng (giờ theo múi giờ của máy chủ):

```text
0 3 * * * COFFEE_ENV=staging /opt/coffee-pos/bin/backup.sh >>/opt/coffee-pos/staging/backup.log 2>&1 || echo "Sao lưu staging thất bại"
```

Cron gửi dòng cuối qua email khi máy đã cấu hình `MAILTO`. Chưa có cảnh báo tự động thì mỗi tuần kiểm tra đích sao lưu có bản mới.

- File có tên `coffee-pos-<môi trường>-<giờ UTC>.dump.age`. Bản quá 30 ngày chỉ bị xóa sau khi bản mới đã gửi xong.
- Kho S3 nên có khóa riêng chỉ dùng được bucket này. Nếu khóa không được phép xóa, script vẫn chạy và in cảnh báo; khi đó đặt quy tắc tự xóa sau 30 ngày trên bucket.
- Thử khôi phục định kỳ theo [restore.md](restore.md).

## Đổi cấu hình

Đổi biến trong `env`, `compose.yaml` hoặc `Caddyfile` thì áp dụng bằng cách triển khai lại image trong `current`. Riêng `Caddyfile` cần thêm:

```sh
docker restart coffee-pos-staging-caddy-1
```

Đổi mật khẩu PostgreSQL phải đổi trong database trước, rồi sửa `POSTGRES_PASSWORD` và triển khai lại ngay:

```sh
docker exec -it coffee-pos-staging-postgres-1 psql -U coffee -c '\password coffee'
```

Giới hạn số lần đăng nhập dựa vào IP mà Caddy ghi trong `X-Forwarded-For`. Nếu Docker dùng dải mạng ngoài `TRUSTED_PROXIES` của `compose.yaml`, hoặc có thêm proxy, CDN trước Caddy, thì phải sửa cấu hình; nếu không mọi người dùng chung một giới hạn.

RAM của server phải từ 512 MiB trở lên, vì băm mật khẩu có thể dùng đến 256 MiB cùng lúc.

## Khi server không lên

```sh
docker ps -a --filter label=com.docker.compose.project=coffee-pos-staging
docker logs --tail 100 coffee-pos-staging-server-1
tail -n 100 /opt/coffee-pos/staging/deploy.log
df -h
```

Hay gặp: đầy ổ đĩa, PostgreSQL không khởi động, sai `POSTGRES_PASSWORD`. Sửa xong thì triển khai lại image trong `current`.

Hai môi trường trên cùng một VPS không thể cùng mở cổng 80 và 443. Trước khi thêm môi trường thứ hai phải đặt `HTTP_PORT`, `HTTPS_PORT` khác, hoặc dùng một proxy chung ở phía trước.
