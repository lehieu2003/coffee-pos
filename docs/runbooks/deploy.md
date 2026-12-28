# Triển khai và sao lưu

Ví dụ dùng môi trường `staging`; thay bằng `production` khi cần.

## Trên máy chủ có gì

| Đường dẫn | Nội dung |
|---|---|
| `/opt/coffee-pos/{compose.yaml,Caddyfile,bin/}` | Chép từ thư mục `deploy/` của repo |
| `/opt/coffee-pos/staging/env` | Cấu hình và bí mật, quyền 600 |
| `/opt/coffee-pos/staging/current` | Image đang chạy, dạng `image@sha256:…` |
| `/opt/coffee-pos/staging/previous` | Image chạy trước đó |
| `/opt/coffee-pos/staging/{deploy,backup,restore}.log` | Chi tiết của từng script; quá 1 MiB thì chuyển sang `.log.1` |

Container, volume và mạng thuộc project Compose `coffee-pos-staging`. Đổi thư mục gốc bằng `COFFEE_ROOT`.

## Cài đặt lần đầu

1. Cài Docker Engine kèm Compose v2.24 trở lên, và `age` bằng `apt install age`. Gói này là 1.1.1 trên Ubuntu 24.04 và 1.2.1 trên Debian 13.

2. Dùng root tạo thư mục rồi giao cho người dùng chạy script (ví dụ là `deploy`). Người dùng này cần quyền dùng Docker, tức là tương đương root trên máy đó.

   ```sh
   sudo install -d -m 755 -o deploy -g deploy /opt/coffee-pos
   sudo install -d -m 700 -o deploy -g deploy /opt/coffee-pos/staging
   ```

3. Bằng người dùng `deploy`, chép `deploy/compose.yaml`, `deploy/Caddyfile` và `deploy/bin/` vào `/opt/coffee-pos/`, rồi chạy lệnh dưới. Caddy không chạy bằng quyền đọc mọi file, nên thiếu lệnh này nó có thể báo "permission denied" và ngừng phục vụ.

   ```sh
   chmod 644 /opt/coffee-pos/Caddyfile /opt/coffee-pos/compose.yaml
   ```

4. Trên máy của người giữ khóa, **không phải VPS**, tạo khóa sao lưu. Từ bản 1.4, `age-keygen` mặc định tạo khóa `age1pq1…` mà `age` trong apt không dùng được, nên phải thêm `-pq=false`:

   ```sh
   age-keygen -pq=false -o coffee-pos-backup.txt    # age 1.4 trở lên
   age-keygen -o coffee-pos-backup.txt              # age cũ hơn
   ```

   Cất file này ở hai nơi an toàn. Mất nó thì không đọc được bản sao lưu nào.

5. Chép `deploy/env.example` thành `/opt/coffee-pos/staging/env`, chạy `chmod 600` với file đó, rồi điền giá trị. `BACKUP_AGE_RECIPIENT` là dòng `public key` mà `age-keygen` in ra.

6. Trỏ tên miền về VPS bằng bản ghi A. **Không tạo bản ghi AAAA:** Caddy chỉ nghe IPv4, vì qua mạng của Docker mọi client IPv6 sẽ bị tính là một IP khi giới hạn đăng nhập.

7. Nếu đang thay một máy chủ đã mất thì dừng ở đây và làm theo [restore.md](restore.md#mất-cả-máy-chủ).

8. Triển khai như bên dưới.

9. Tạo quản lý đầu tiên. Mật khẩu 10–128 ký tự, đọc từ stdin nên không nằm trong lịch sử lệnh:

   ```sh
   read -rs password
   printf '%s\n' "$password" | docker exec -i coffee-pos-staging-server-1 \
     /coffee-server create-manager --username <tên đăng nhập> --display-name "<tên hiển thị>"
   unset password
   ```

10. Chạy `COFFEE_ENV=staging /opt/coffee-pos/bin/backup.sh`, tải bản vừa tạo về máy giữ khóa và [thử khôi phục](restore.md#thử-khôi-phục-định-kỳ). Chưa khôi phục thử được thì coi như chưa có sao lưu.

11. Đặt lịch sao lưu hằng đêm.

Cất ngoài VPS, cùng chỗ với khóa giải mã: khóa truy cập kho S3, và digest đang chạy (file `current`) sau mỗi lần triển khai nếu lịch sử CD không còn.

## Triển khai

`<digest>` là phần sau `sha256:` của image đã qua CI. Lấy ở bản tóm tắt lượt chạy CD trên GitHub Actions, ở trang package `coffee-pos-server` trên GitHub, hoặc bằng lệnh:

```sh
docker buildx imagetools inspect ghcr.io/lehieu2003/coffee-pos-server:<tag> --format '{{.Manifest.Digest}}'
```

```sh
COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh ghcr.io/lehieu2003/coffee-pos-server@sha256:<digest>
```

Script tải image, sao lưu, chạy migration, đổi image rồi chờ `/readyz` tối đa 60 giây.

| Mã thoát | Ý nghĩa | Việc cần làm |
|---|---|---|
| 0 | Bản mới đã sẵn sàng | Không |
| 1 | Không triển khai được; bản trước (nếu có) vẫn phục vụ hoặc đã được đưa trở lại | Đọc `deploy.log` |
| 2 | Tham số, cấu hình hoặc dữ liệu không phù hợp; chưa đổi server và database | Sửa theo thông báo |
| 3 | Không bản nào sẵn sàng | Xử lý ngay, xem [Khi server không lên](#khi-server-không-lên) |

SSH rớt trước bước `Đổi sang bản mới` thì lượt triển khai có thể dừng, bản trước vẫn phục vụ và chỉ cần chạy lại. Từ bước đó trở đi script chạy đến cùng dù mất kết nối; xem kết quả trong `deploy.log`.

Migration chỉ chờ khóa của một bảng 5 giây, để không làm nghẽn quán. Nếu `deploy.log` có `lock timeout` thì đang có giao dịch dài; triển khai lại sau ít phút.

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

`deploy.sh` tự sao lưu trước mỗi lần đổi. Lịch hằng đêm đặt trong crontab của cùng người dùng, giờ theo múi giờ của máy chủ. Chi tiết nằm trong `backup.log`:

```text
0 3 * * * COFFEE_ENV=staging /opt/coffee-pos/bin/backup.sh >/dev/null
```

Khi thất bại, thông báo lỗi ra stderr và cron gửi qua email nếu máy đã cấu hình `MAILTO`. Chưa có cảnh báo tự động thì mỗi tuần kiểm tra đích sao lưu có bản mới.

- File có tên `coffee-pos-<môi trường>-<giờ UTC>.dump.age`. Sau khi bản mới đã gửi xong, bản quá 30 ngày bị xóa, nhưng luôn giữ ít nhất 7 bản mới nhất. Bản `-empty` không được tính vào 7 bản này.
- Bản có giờ ở tương lai cũng không được tính, và không bao giờ bị xóa tự động. Khi thấy cảnh báo, kiểm tra đồng hồ của máy bằng `timedatectl` rồi tự xóa file đặt sai giờ.
- Database chưa có nhân viên nào thì bản sao lưu có thêm đuôi `-empty`. Nếu ở đích đã có bản có dữ liệu, script báo lỗi thay vì sao lưu, vì database có thể đã mất dữ liệu.
- Kho S3 nên có khóa riêng chỉ dùng được bucket này. Nếu khóa không được phép xóa, script vẫn chạy và in cảnh báo; khi đó đặt quy tắc tự xóa trên bucket.

## Đổi cấu hình

Đổi `env`, `compose.yaml` hoặc `Caddyfile` xong thì triển khai lại image trong `current`. Riêng `Caddyfile` cần thêm:

```sh
chmod 644 /opt/coffee-pos/Caddyfile
docker restart coffee-pos-staging-caddy-1
```

`Caddyfile` chỉ cho `PUT /v1/products/{id}/image` nhận tới 11 MB, mọi đường dẫn khác 2 MB. Máy còn `Caddyfile` cũ thì ảnh món trên 2 MB bị từ chối.

Đổi mật khẩu PostgreSQL phải đổi trong database trước, rồi sửa `POSTGRES_PASSWORD` và triển khai lại ngay:

```sh
docker exec -it coffee-pos-staging-postgres-1 psql -U coffee -c '\password coffee'
```

Giới hạn số lần đăng nhập dựa vào IP mà Caddy ghi trong `X-Forwarded-For`. Nếu Docker dùng dải mạng ngoài `TRUSTED_PROXIES` của `compose.yaml`, hoặc có thêm proxy, CDN trước Caddy, thì phải sửa cấu hình; nếu không mọi người dùng chung một giới hạn.

RAM của server phải từ 512 MiB trở lên. Khi tăng số CPU của server thì tăng cả RAM, vì server băm nhiều mật khẩu cùng lúc hơn.

Khi site chạy HTTPS, trình duyệt được yêu cầu chỉ dùng HTTPS trong một năm. Đừng đổi tên miền này về HTTP.

## Nâng cấp PostgreSQL

Bản vá trong cùng phiên bản lớn, như 18.1 lên 18.2: đổi digest trong `compose.yaml` rồi triển khai lại. Script sao lưu trước khi thay container.

Phiên bản lớn, như 18 lên 19, không đọc được dữ liệu cũ. Nếu chỉ đổi `compose.yaml`, script từ chối và thoát 2. Làm ngoài giờ bán hàng:

1. Thử toàn bộ các bước này ở staging trước.
2. Dừng server, để không có thay đổi nào sau bản sao lưu, rồi sao lưu:

   ```sh
   docker stop coffee-pos-staging-server-1
   COFFEE_ENV=staging /opt/coffee-pos/bin/backup.sh
   ```

3. Tải bản vừa tạo về máy giữ khóa và khôi phục thử bằng `compose.yaml` mới, theo [restore.md](restore.md#thử-khôi-phục-định-kỳ). Chỉ làm tiếp khi số liệu khớp.
4. Chép volume cũ sang volume khác để còn đường lùi, rồi xóa volume cũ:

   ```sh
   docker rm -f coffee-pos-staging-server-1 coffee-pos-staging-postgres-1
   docker volume create coffee-pos-staging_postgres-18
   docker run --rm -v coffee-pos-staging_postgres-data:/from:ro -v coffee-pos-staging_postgres-18:/to \
     --entrypoint cp <image PostgreSQL cũ> -a /from/. /to/
   docker volume rm coffee-pos-staging_postgres-data
   ```

5. Chép `compose.yaml` mới lên VPS, rồi khôi phục bản sao lưu theo [restore.md](restore.md). Script tạo database mới và bật lại server.
6. Kiểm tra số nhân viên, món. Sau vài ngày ổn định thì xóa `coffee-pos-staging_postgres-18`.

## Khi server không lên

```sh
docker ps -a --filter label=com.docker.compose.project=coffee-pos-staging
docker logs --tail 100 coffee-pos-staging-server-1
tail -n 100 /opt/coffee-pos/staging/deploy.log
df -h
```

Hay gặp: đầy ổ đĩa, PostgreSQL không khởi động, sai `POSTGRES_PASSWORD`, `Caddyfile` không đọc được. Sửa xong thì triển khai lại image trong `current`:

```sh
COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh "$(cat /opt/coffee-pos/staging/current)"
```

Lệnh này cũng là cách dọn khi một script bị `kill -9` hoặc máy mất điện giữa chừng: nó bật lại server, xóa container dở dang, file tạm và database `coffee_restore` còn sót. Riêng `restore.sh` bị ngắt như vậy có thể để lại `plain.dump` **chưa mã hóa** trong `/opt/coffee-pos/staging/tmp.*`, nên phải chạy ngay.

## Khi một script bị treo

Mọi lệnh có thể treo đều có thời hạn. Quá hạn thì lệnh bị dừng, script báo lỗi và nhả khóa:

| Việc | Thời hạn |
|---|---|
| Chờ script khác nhả khóa | 5 phút (`LOCK_TIMEOUT`) |
| Tải image; khởi động PostgreSQL và Caddy | 10 phút mỗi lệnh (`PULL_TIMEOUT`) |
| Migration | 10 phút (`MIGRATE_TIMEOUT`), chờ khóa của bảng 5 giây |
| Chờ lệnh migrate của lượt bị `kill -9` dừng hẳn | 30 giây |
| Chờ xóa container migrate mà Docker đang tạo dở | 10 giây |
| `pg_dump`, kiểm tra, mã hóa, giải mã | 30 phút mỗi lệnh (`DUMP_TIMEOUT`) |
| Gửi bản sao lưu; nhận bản sao lưu; `pg_restore` | 60 phút mỗi lệnh |
| Liệt kê và xóa bản cũ ở đích | 10 phút mỗi lệnh |
| Bật hoặc dừng server | 3 phút |
| Chờ `/readyz` | 60 giây (`READY_TIMEOUT`) |
| Câu SQL và lệnh Docker ngắn | 60 đến 90 giây |

Đổi thời hạn bằng biến môi trường, tính bằng giây, như `DUMP_TIMEOUT=7200` trước tên script.

Muốn dừng sớm hơn:

1. Tìm script đang giữ khóa. Không in ra dòng nào, hoặc dòng không phải script trong `/opt/coffee-pos/bin/`, nghĩa là không có gì đang chạy:

   ```sh
   ps -o pid,etime,args -p "$(cat /opt/coffee-pos/staging/lock)"
   ```

2. Xem nó đang ở bước nào. Đọc file log cùng tên với script:

   ```sh
   tail -n 20 /opt/coffee-pos/staging/deploy.log
   ```

3. Dừng nó:

   ```sh
   kill "$(cat /opt/coffee-pos/staging/lock)"
   ```

   Script dừng các lệnh con, xóa container migrate, file tạm rồi nhả khóa, thường trong vài giây và tối đa 2 phút. Chạy lại lệnh ở bước 1 để biết nó đã dừng.

   Nếu có dòng `Cảnh báo` về container migrate, hãy tự kiểm tra và xóa nó bằng `docker rm -f <ID>`. Container ở trạng thái `created` chưa từng chạy, nên không đụng đến database:

   ```sh
   docker ps -a --filter label=com.docker.compose.project=coffee-pos-staging --filter label=com.docker.compose.oneoff=True
   ```

4. Đã đến bước `Đổi sang bản mới` hoặc `Đổi sang database đã khôi phục` thì script cố ý bỏ qua lệnh dừng. Hãy chờ: các bước này đều có thời hạn.

5. Chỉ khi đã quá 2 phút mà không ở hai bước trên, dùng `kill -9`, chờ 15 giây để các lệnh con tự dừng, rồi triển khai lại image trong `current` để dọn:

   ```sh
   kill -9 "$(cat /opt/coffee-pos/staging/lock)"
   COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh "$(cat /opt/coffee-pos/staging/current)"
   ```

Hai môi trường trên cùng một VPS không thể cùng mở cổng 80 và 443. Trước khi thêm môi trường thứ hai phải đặt `HTTP_PORT`, `HTTPS_PORT` khác, hoặc dùng một proxy chung ở phía trước.
