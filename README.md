# Coffee POS

Hệ thống bán hàng cho quán cafe bán tại quầy: gọi món, thanh toán, pha chế, báo khách bằng pager và tích điểm.

| Thư mục | Nội dung |
|---|---|
| `api/` | Hợp đồng OpenAPI và Go client dùng chung |
| `server/` | REST API bằng Go |
| `desktop/` | App desktop bằng [MyGo](https://github.com/egoist/mygo) |
| `docs/` | Use case, thiết kế và kế hoạch |

## Bắt đầu

Cần Go và `make`, cùng trình biên dịch C cho race detector. Go tự tải đúng phiên bản ghi trong `go.mod`.

```sh
make check                        # mọi kiểm tra mà CI chạy
cd desktop && go tool mygo dev    # mở app desktop
```

Các lệnh khác và quy tắc đóng góp nằm trong [`AGENTS.md`](AGENTS.md). Thiết kế nằm trong [`docs/superpowers/specs`](docs/superpowers/specs).
