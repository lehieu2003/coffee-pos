# Coffee POS

Hệ thống bán hàng cho quán cafe bán tại quầy: gọi món, thanh toán, pha chế, báo khách bằng pager và tích điểm.

| Thư mục | Nội dung |
|---|---|
| `api/` | Hợp đồng OpenAPI và Go client dùng chung |
| `server/` | REST API bằng Go |
| `desktop/` | App desktop bằng [MyGo](https://github.com/egoist/mygo) |
| `deploy/` | Docker Compose, Caddy và script triển khai, sao lưu, khôi phục |
| `docs/` | Use case, thiết kế, kế hoạch và hướng dẫn vận hành |

## Bắt đầu

Cần Go và `make`, cùng trình biên dịch C cho race detector. Go tự tải đúng phiên bản ghi trong `go.mod`.

```sh
make check                        # mọi kiểm tra mà CI chạy
cd desktop && go tool mygo dev    # mở app desktop
```

Các lệnh khác và quy tắc đóng góp nằm trong [`AGENTS.md`](AGENTS.md). Thiết kế nằm trong [`docs/superpowers/specs`](docs/superpowers/specs).

## Triển khai

Mỗi commit trên `main` qua CI được build thành image `ghcr.io/lehieu2003/coffee-pos-server` cho amd64 và arm64, quét lỗ hổng, rồi đưa lên staging khi biến `STAGING_ENABLED` là `true`.

| Tài liệu | Khi nào dùng |
|---|---|
| [`staging-setup.md`](docs/runbooks/staging-setup.md) | Dựng staging lần đầu, từ thuê VPS đến triển khai tự động |
| [`deploy.md`](docs/runbooks/deploy.md) | Triển khai tay, quay lại bản trước, sao lưu, xử lý sự cố |
| [`restore.md`](docs/runbooks/restore.md) | Khôi phục database |
