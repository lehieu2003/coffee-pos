# Dựng staging lần đầu

Tài liệu này dành cho người chưa từng quản lý máy chủ. Làm lần lượt từ trên xuống, mất khoảng hai giờ. Sau đó mỗi lần code được merge vào `main`, GitHub tự đưa bản mới lên staging.

Staging là hệ thống thử, giống quán thật nhưng dùng dữ liệu thử. Đừng nhập thông tin thật của khách vào đây.

Trong mọi ví dụ:

| Ví dụ | Thay bằng |
|---|---|
| `203.0.113.10` | Địa chỉ IPv4 của VPS |
| `pos.example.com` | Tên miền của staging |

Repo này công khai. **Không ghi IP, tên miền, mật khẩu hay khóa thật vào file, commit, PR hoặc issue.** Ghi vào trình quản lý mật khẩu.

## Lệnh chạy ở đâu

Mỗi khối lệnh có ghi nơi chạy. Chạy nhầm chỗ là lỗi hay gặp nhất.

| Tên | Là gì | Dấu nhắc trông như |
|---|---|---|
| **Máy của bạn** | Terminal trên macOS, Linux, hoặc Git Bash trên Windows. Không dùng PowerShell | `ban@laptop ~ %` |
| **VPS, root** | Sau khi chạy `ssh -i ~/.ssh/coffee-admin root@203.0.113.10` | `root@vps:~#` |
| **VPS, deploy** | Đang ở root, chạy `su - deploy` | `deploy@vps:~$` |

Gõ `exit` để lùi lại một bước. Không chắc đang ở đâu thì gõ `whoami; hostname`.

Trên máy của bạn cần có `git`, `age` (từ <https://github.com/FiloSottile/age>; macOS: `brew install age`), Docker để thử khôi phục, và `gh` (từ <https://cli.github.com>) đã chạy `gh auth login` bằng tài khoản quản trị repo.

## 1. Thuê VPS

Chọn máy có:

- Ubuntu **24.04 LTS**.
- Từ **2 GB RAM**, 2 CPU, ổ đĩa 40 GB. Dưới 2 GB thì PostgreSQL và server có thể bị hệ điều hành tắt.
- Một địa chỉ **IPv4** công khai.
- Đặt ở nơi gần quán, như Singapore hoặc Việt Nam.

Trước khi bấm tạo máy, tạo khóa SSH để đăng nhập. Hãy đặt mật khẩu cho khóa khi được hỏi:

```sh
# Máy của bạn
ssh-keygen -t ed25519 -f ~/.ssh/coffee-admin -C coffee-admin
cat ~/.ssh/coffee-admin.pub
```

Dòng in ra bắt đầu bằng `ssh-ed25519`. Dán dòng đó vào ô "SSH key" của nhà cung cấp. File không có đuôi `.pub` là khóa bí mật, không gửi cho ai.

Tạo máy xong, đăng nhập:

```sh
# Máy của bạn
ssh -i ~/.ssh/coffee-admin root@203.0.113.10
```

Lần đầu nó hỏi `Are you sure you want to continue connecting`. Gõ `yes`. **Kết quả mong đợi:** dấu nhắc `root@…#`.

Nếu nhà cung cấp cho đăng nhập bằng `ubuntu` thay vì `root`: đăng nhập bằng `ubuntu`, chạy `sudo cp ~/.ssh/authorized_keys /root/.ssh/authorized_keys`, thoát ra rồi đăng nhập lại bằng `root`.

## 2. Trỏ tên miền

Ở trang quản lý tên miền, thêm **đúng một bản ghi A**:

| Loại | Tên | Giá trị |
|---|---|---|
| A | `pos` | `203.0.113.10` |

- **Không tạo bản ghi AAAA**, và xóa nếu nhà cung cấp tự tạo. Có AAAA thì một số máy không vào được.
- Dùng Cloudflare thì tắt đám mây màu cam (chọn "DNS only").

```sh
# Máy của bạn
nslookup pos.example.com
```

**Kết quả mong đợi:** có `203.0.113.10` và không có địa chỉ nào chứa dấu `:` ở phần trả lời. Chưa thấy thì chờ 10 phút đến vài giờ. Làm tiếp bước 3 trong lúc chờ, nhưng phải xong trước bước 9.

## 3. Cài đặt máy chủ

```sh
# VPS, root
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get upgrade -y
apt-get install -y docker.io docker-compose-v2 age cron git nano ufw unattended-upgrades
timedatectl set-timezone Asia/Ho_Chi_Minh
docker compose version
```

**Kết quả mong đợi:** dòng cuối là `Docker Compose version` từ 2.24 trở lên.

Máy 2 GB RAM nên có thêm bộ nhớ tạm trên đĩa:

```sh
# VPS, root
fallocate -l 2G /swapfile
chmod 600 /swapfile
mkswap /swapfile
swapon /swapfile
echo '/swapfile none swap sw 0 0' >>/etc/fstab
free -h
```

**Kết quả mong đợi:** dòng `Swap` ghi `2.0Gi`.

### Tường lửa

Chạy đúng thứ tự. Bật tường lửa trước khi cho phép SSH thì bạn tự khóa mình ở ngoài.

```sh
# VPS, root
ufw allow 22/tcp
ufw allow 80/tcp
ufw allow 443/tcp
ufw --force enable
ufw status
```

**Kết quả mong đợi:** `Status: active` và ba cổng 22, 80, 443. Nếu nhà cung cấp có tường lửa riêng trên trang web, mở đúng ba cổng này ở đó nữa. Không mở cổng 5432 của PostgreSQL.

### Tắt đăng nhập bằng mật khẩu

Chỉ làm khi bạn đang vào được bằng khóa, như ở bước 1.

```sh
# VPS, root
printf 'PasswordAuthentication no\nKbdInteractiveAuthentication no\n' >/etc/ssh/sshd_config.d/00-coffee.conf
sshd -t && systemctl reload ssh
sshd -T | grep -i '^passwordauthentication'
```

**Kết quả mong đợi:** `passwordauthentication no`. **Giữ cửa sổ này mở**, mở cửa sổ thứ hai và thử đăng nhập lại. Vào được rồi mới đóng cửa sổ cũ.

## 4. Tạo người dùng `deploy` và chép file

```sh
# VPS, root
adduser --disabled-password --gecos "" deploy
usermod -aG docker deploy
install -d -m 755 -o deploy -g deploy /opt/coffee-pos
install -d -m 700 -o deploy -g deploy /opt/coffee-pos/staging
su - deploy
```

Dấu nhắc đổi thành `deploy@…$`. Người dùng này điều khiển được Docker, tức là có quyền tương đương root, nên chỉ dùng cho việc này.

```sh
# VPS, deploy
docker ps
git clone --depth 1 https://github.com/lehieu2003/coffee-pos.git ~/coffee-pos
cp -R ~/coffee-pos/deploy/compose.yaml ~/coffee-pos/deploy/Caddyfile ~/coffee-pos/deploy/bin /opt/coffee-pos/
chmod 644 /opt/coffee-pos/Caddyfile /opt/coffee-pos/compose.yaml
ls /opt/coffee-pos
```

**Kết quả mong đợi:** `docker ps` in một dòng tiêu đề, không báo `permission denied`. `ls` in `Caddyfile bin compose.yaml staging`.

## 5. Khóa mã hóa bản sao lưu

Bản sao lưu được mã hóa trước khi rời VPS. Muốn đọc lại phải có khóa bí mật, nên khóa **không được nằm trên VPS**.

```sh
# Máy của bạn
age-keygen -pq=false -o coffee-pos-backup.txt    # age 1.4 trở lên
age-keygen -o coffee-pos-backup.txt              # age cũ hơn, khi lệnh trên báo lỗi
```

Chạy cả hai dòng cũng được: một dòng sẽ báo lỗi, dòng kia tạo file. **Kết quả mong đợi:** một dòng `Public key: age1…`, dài khoảng 62 ký tự. Nếu nó bắt đầu bằng `age1pq1` thì xóa file và chạy lại lệnh thứ nhất.

- Dòng `age1…` là khóa công khai, dùng ở bước 7.
- File `coffee-pos-backup.txt` là khóa bí mật. Cất ở **hai nơi**: trình quản lý mật khẩu, và một USB để ở nhà. Mất cả hai thì không ai đọc được bản sao lưu nào nữa.

## 6. Nơi chứa bản sao lưu

Dùng dịch vụ lưu trữ tương thích S3 của một nhà cung cấp **khác** với nơi thuê VPS, để một sự cố không làm mất cả hai. Trên trang của họ:

1. Tạo một bucket **riêng tư** (private), chỉ dùng cho Coffee POS.
2. Tạo khóa truy cập chỉ có quyền đọc, ghi và liệt kê trên đúng bucket đó. Có quyền xóa thì bản cũ được dọn tự động sau 30 ngày; không có thì đặt quy tắc tự xóa trên bucket.
3. Ghi lại bốn thứ: địa chỉ endpoint, region, access key ID, secret access key. Secret thường chỉ hiện một lần.

Cất khóa truy cập này cùng chỗ với file `age`. Khi mất VPS, bạn cần cả hai để lấy lại dữ liệu.

Chưa có S3 thì vẫn làm tiếp được: để trống `BACKUP_TARGET`. Khi đó bản sao lưu nằm ngay trên VPS và **mất cùng VPS**, nên chỉ dùng tạm cho staging.

## 7. File cấu hình

```sh
# VPS, deploy
cp ~/coffee-pos/deploy/env.example /opt/coffee-pos/staging/env
chmod 600 /opt/coffee-pos/staging/env
openssl rand -hex 32
nano /opt/coffee-pos/staging/env
```

Lệnh `openssl` in một chuỗi ngẫu nhiên, dùng làm mật khẩu PostgreSQL. Điền sau dấu `=`, **không thêm dấu nháy hay khoảng trắng**:

| Biến | Giá trị |
|---|---|
| `SITE_ADDRESS` | `pos.example.com`, không có `https://` |
| `POSTGRES_PASSWORD` | Chuỗi `openssl` vừa in |
| `BACKUP_AGE_RECIPIENT` | Khóa công khai `age1…` ở bước 5 |
| `BACKUP_TARGET` | `s3://ten-bucket/staging` |
| `BACKUP_S3_ENDPOINT` | Có `https://`, như `https://s3.example.com` |
| `BACKUP_S3_REGION` | Theo nhà cung cấp |
| `BACKUP_S3_ACCESS_KEY_ID`, `BACKUP_S3_SECRET_ACCESS_KEY` | Khóa ở bước 6 |

Trong `nano`: `Ctrl+O` rồi `Enter` để lưu, `Ctrl+X` để thoát. Kiểm tra còn dòng nào chưa điền:

```sh
# VPS, deploy
grep -E '^[A-Z0-9_]+=$' /opt/coffee-pos/staging/env
```

**Kết quả mong đợi:** không in gì. Nếu chưa dùng S3 thì chỉ còn các dòng `BACKUP_TARGET` và `BACKUP_S3_…`.

## 8. Mở công khai image

VPS tải image từ GitHub mà không đăng nhập, nên package phải công khai. Package chỉ xuất hiện sau khi workflow **Staging** chạy lần đầu, tức là sau lần merge đầu tiên vào `main` có workflow này.

Trên trang GitHub: ảnh đại diện → **Your profile** → **Packages** → `coffee-pos-server` → **Package settings** → **Change visibility** → **Public**. Image chỉ chứa code của repo công khai này, không có bí mật. Việc này không đổi ngược lại được.

Mở tab **Actions** của repo → **Staging** → lượt mới nhất có dấu xanh. Phần tóm tắt có một dòng dạng `ghcr.io/lehieu2003/coffee-pos-server@sha256:…`. Chép cả dòng, thay vào chỗ `<image>` dưới đây:

```sh
# VPS, deploy
docker pull <image>
```

**Kết quả mong đợi:** `Status: Downloaded newer image`. Nếu báo `denied` hoặc `unauthorized` thì package chưa công khai.

## 9. Triển khai lần đầu

Làm bằng tay lần đầu để thấy rõ nếu có lỗi. `<image>` là dòng đã chép ở bước 8.

```sh
# VPS, deploy
COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh <image>
```

**Kết quả mong đợi:** các dòng `Tải …`, `Khởi động database`, `Chạy migration`, `Đổi sang bản mới`, và cuối cùng là `Đã triển khai …`. Báo `Lỗi:` thì xem [bảng mã thoát](deploy.md#triển-khai).

```sh
# Máy của bạn
curl -i https://pos.example.com/readyz
```

**Kết quả mong đợi:** `HTTP/2 200`. Lần đầu Caddy cần tối đa vài phút để xin chứng chỉ. Vẫn lỗi thì kiểm tra lại bước 2, tường lửa, rồi xem `docker logs coffee-pos-staging-caddy-1` trên VPS.

### Tạo quản lý đầu tiên

Mật khẩu từ 10 đến 128 ký tự. Dòng `read` chờ bạn gõ mật khẩu rồi bấm Enter; màn hình **không hiện gì** khi gõ. Dán từng dòng một, không dán cả khối.

```sh
# VPS, deploy
read -rs password
printf '%s\n' "$password" | docker exec -i coffee-pos-staging-server-1 /coffee-server create-manager --username quanly --display-name "Quản lý"
unset password
```

**Kết quả mong đợi:** không có dòng `Lỗi`. Mở app desktop, nhập địa chỉ `https://pos.example.com` và đăng nhập bằng `quanly`.

## 10. Sao lưu, và thử khôi phục

```sh
# VPS, deploy
COFFEE_ENV=staging /opt/coffee-pos/bin/backup.sh
```

**Kết quả mong đợi:** lần đầu có thêm các dòng tải image `rclone`; dòng cuối là `Đã sao lưu: …/coffee-pos-staging-<giờ>.dump.age`. Tên có đuôi `-empty` nghĩa là chưa tạo quản lý; quay lại bước 9.

**Chưa khôi phục thử được thì coi như chưa có sao lưu.** Tải file đó về máy của bạn từ trang quản lý S3. Nếu bản sao lưu nằm trên VPS:

```sh
# Máy của bạn
scp -i ~/.ssh/coffee-admin 'root@203.0.113.10:/opt/coffee-pos/staging/backups/*.dump.age' .
```

Khôi phục vào một hệ thống tạm trên máy của bạn, không đụng đến staging. Để file sao lưu và `coffee-pos-backup.txt` trong thư mục repo đã clone, rồi làm theo [Thử khôi phục định kỳ](restore.md#thử-khôi-phục-định-kỳ).

**Kết quả mong đợi:** dòng `Đã khôi phục`, và cột `nhan_vien` ít nhất là 1. Sau đó chuyển `coffee-pos-backup.txt` về nơi cất, không để lại trong thư mục repo.

### Lịch hằng đêm

```sh
# VPS, deploy
echo '0 3 * * * COFFEE_ENV=staging /opt/coffee-pos/bin/backup.sh >/dev/null' | crontab -
crontab -l
```

**Kết quả mong đợi:** in lại đúng dòng đó. Lệnh này thay toàn bộ crontab của `deploy`. Hôm sau kiểm tra đã có file mới, và mỗi tuần xem lại một lần, vì chưa có cảnh báo tự động.

## 11. Khóa SSH cho GitHub

GitHub cần một khóa **riêng**, không dùng chung với khóa của bạn. Khóa này chỉ chạy được `deploy.sh`: người lấy được nó cũng không mở được dòng lệnh trên VPS, và chỉ triển khai được image của repo này.

Tạo khóa không có mật khẩu, vì GitHub không gõ mật khẩu được:

```sh
# Máy của bạn
ssh-keygen -t ed25519 -N "" -f ~/.ssh/coffee-cd-staging -C coffee-cd-staging
```

Đưa phần công khai lên VPS. Chép nguyên khối, không sửa dấu nháy hay dấu `\`:

```sh
# Máy của bạn
printf 'restrict,command="COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh \\"$SSH_ORIGINAL_COMMAND\\"" %s\n' "$(cat ~/.ssh/coffee-cd-staging.pub)" >coffee-authorized-keys
cat coffee-authorized-keys
ssh -i ~/.ssh/coffee-admin root@203.0.113.10 'install -d -m 700 -o deploy -g deploy /home/deploy/.ssh && install -m 600 -o deploy -g deploy /dev/stdin /home/deploy/.ssh/authorized_keys' <coffee-authorized-keys
rm coffee-authorized-keys
```

Lệnh `cat` phải in **một dòng** dạng:

```text
restrict,command="COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh \"$SSH_ORIGINAL_COMMAND\"" ssh-ed25519 AAAA… coffee-cd-staging
```

Thử khóa có bị giới hạn không:

```sh
# Máy của bạn
ssh -i ~/.ssh/coffee-cd-staging -o IdentitiesOnly=yes deploy@203.0.113.10 id; echo "mã thoát $?"
```

**Kết quả mong đợi:** `Lỗi: cần đúng một tham số dạng …` và `mã thoát 2`. Nếu thấy `uid=…` hoặc dấu nhắc của VPS thì khóa **chưa bị giới hạn**: làm lại bước này trước khi đi tiếp.

## 12. Cấu hình GitHub

Các lệnh này đổi cài đặt của repo, nên chỉ chủ dự án hoặc coordinator chạy. Tất cả chạy trên **máy của bạn**.

Tạo environment `staging`, chỉ cho nhánh `main` dùng bí mật của nó:

```sh
gh api -X PUT repos/lehieu2003/coffee-pos/environments/staging --input - <<<'{"deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}'
gh api -X POST repos/lehieu2003/coffee-pos/environments/staging/deployment-branch-policies -f name=main
```

Lấy khóa của máy chủ, để GitHub nhận ra đúng VPS của bạn:

```sh
ssh-keyscan -t ed25519 203.0.113.10 >coffee-known-hosts
ssh-keygen -lf coffee-known-hosts
ssh -i ~/.ssh/coffee-admin root@203.0.113.10 ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
```

**Hai dòng `SHA256:…` phải giống nhau.** Khác nhau thì dừng lại và hỏi người rành kỹ thuật.

Nhập bí mật và biến. `STAGING_HOST` phải viết giống hệt địa chỉ đã dùng trong `ssh-keyscan`:

```sh
gh secret set STAGING_SSH_KEY --env staging --repo lehieu2003/coffee-pos <~/.ssh/coffee-cd-staging
gh secret set STAGING_KNOWN_HOSTS --env staging --repo lehieu2003/coffee-pos <coffee-known-hosts
gh secret set STAGING_HOST --env staging --repo lehieu2003/coffee-pos --body 203.0.113.10
gh secret set STAGING_URL --env staging --repo lehieu2003/coffee-pos --body https://pos.example.com
gh variable set STAGING_USER --env staging --repo lehieu2003/coffee-pos --body deploy
gh secret list --env staging --repo lehieu2003/coffee-pos
```

**Kết quả mong đợi:** danh sách có bốn bí mật. Địa chỉ và tên miền là *secret* chứ không phải *variable*, vì log của repo công khai ai cũng đọc được và GitHub chỉ che secret.

Đã nhập xong thì xóa khóa trên máy. Khi cần lại, tạo khóa mới theo bước 11:

```sh
rm ~/.ssh/coffee-cd-staging ~/.ssh/coffee-cd-staging.pub coffee-known-hosts
```

### Khóa nhánh `main`

Mọi thứ vào `main` sẽ tự lên staging, nên phải chặn đẩy thẳng và chặn merge khi CI đỏ:

```sh
gh api -X PUT repos/lehieu2003/coffee-pos/branches/main/protection --input - <<<'{"required_status_checks":{"strict":true,"contexts":["ci-ok"]},"enforce_admins":true,"required_pull_request_reviews":null,"restrictions":null}'
```

Cho Dependabot báo và sửa thư viện có lỗ hổng, và đặt quyền mặc định của workflow là chỉ đọc:

```sh
gh api -X PUT repos/lehieu2003/coffee-pos/vulnerability-alerts
gh api -X PUT repos/lehieu2003/coffee-pos/automated-security-fixes
gh api -X PUT repos/lehieu2003/coffee-pos/actions/permissions/workflow -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false
```

## 13. Bật triển khai tự động

`STAGING_ENABLED` là biến của **repo**, không phải của environment:

```sh
# Máy của bạn
gh variable set STAGING_ENABLED --repo lehieu2003/coffee-pos --body true
gh run list --repo lehieu2003/coffee-pos --workflow staging.yml --limit 1
gh run rerun <ID in ở dòng trên> --repo lehieu2003/coffee-pos
```

GitHub chỉ cho chạy lại lượt trong 30 ngày gần nhất. Quá hạn, hoặc job `deploy` vẫn bị bỏ qua, thì merge một PR bất kỳ vào `main`.

**Kết quả mong đợi:** ở tab **Actions** → **Staging**, ba job `build`, `scan`, `deploy` đều xanh, và tóm tắt có `Smoke test đạt`. Từ nay mỗi lần merge đều tự triển khai.

Muốn tạm dừng, như khi sửa VPS: chạy lại lệnh đầu với `--body false`.

## Khi có lỗi

| Thấy gì trong Actions | Làm gì |
|---|---|
| `Chưa cấu hình xong` | Thiếu hoặc sai bí mật được nêu tên; làm lại bước 12 |
| `Khóa máy chủ không khớp` | Vừa cài lại VPS thì lấy lại khóa máy chủ ở bước 12. Không cài lại gì thì **đừng bỏ qua**, có thể có người giả làm VPS |
| `VPS từ chối khóa SSH` | Làm lại bước 11 rồi nhập lại `STAGING_SSH_KEY` |
| `Không kết nối được VPS` | VPS tắt, sai `STAGING_HOST`, hoặc tường lửa chặn cổng 22 |
| `Không tải được image khi không đăng nhập` | Làm bước 8 |
| `Cấu hình trên VPS không phù hợp` | Sửa theo dòng `Lỗi:` trong log |
| `Triển khai thất bại` | Bản trước vẫn chạy. Trên VPS xem `tail -n 100 /opt/coffee-pos/staging/deploy.log` |
| `KHẨN CẤP: staging đang ngừng` | [Khi server không lên](deploy.md#khi-server-không-lên) |
| `Mất kết nối SSH` | Lượt đó có thể vẫn chạy. Xem `deploy.log` trước, rồi mới chạy lại |
| `Smoke test thất bại` | Tên miền hoặc chứng chỉ có vấn đề, hay bản mới lỗi. Cần quay lại thì xem dưới đây |
| `Image có lỗ hổng đã có bản vá` | Người viết code nâng thư viện hoặc image gốc |
| `Chưa quét được …` | Dịch vụ bên ngoài không trả lời, không phải lỗ hổng. Chạy lại job |
| `Bỏ qua triển khai` | Bình thường: đã có bản mới hơn |

**Quay lại bản trước:**

```sh
# VPS, deploy
COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh "$(cat /opt/coffee-pos/staging/previous)"
```

Lần merge sau sẽ lại đưa bản mới lên, nên hãy hoàn tác thay đổi lỗi bằng một PR. Chạy lại một lượt Staging cũ không quay lại được: lượt cũ tự nhường cho commit mới hơn.

## Việc về sau

- **Khi `deploy/` trong repo thay đổi**, GitHub không tự cập nhật các file đó trên VPS. Chép lại rồi triển khai lại bản đang chạy:

  ```sh
  # VPS, deploy
  git -C ~/coffee-pos pull
  cp -R ~/coffee-pos/deploy/compose.yaml ~/coffee-pos/deploy/Caddyfile ~/coffee-pos/deploy/bin /opt/coffee-pos/
  chmod 644 /opt/coffee-pos/Caddyfile /opt/coffee-pos/compose.yaml
  COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh "$(cat /opt/coffee-pos/staging/current)"
  docker restart coffee-pos-staging-caddy-1
  ```

- **Đổi khóa SSH của GitHub** mỗi năm, hoặc ngay khi nghi bị lộ: làm lại bước 11 và lệnh `STAGING_SSH_KEY` ở bước 12. Khóa cũ mất hiệu lực ngay khi `authorized_keys` được thay.
- **Mỗi quý** thử khôi phục một bản sao lưu.
- **Mỗi tháng** đăng nhập root, chạy `apt-get update`, `apt-get upgrade -y` và `reboot`. Các container tự chạy lại sau khi máy khởi động.
