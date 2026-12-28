// Package receipt là trang hóa đơn công khai. Ai có đường dẫn đều xem được và trang mở ra Internet qua đường hầm, nên nó
// chỉ có những gì in trên hóa đơn: không có tên nhân viên, mã nội bộ, ca hay tiền khách đưa. Ghi chú của món cũng
// không có, vì thu ngân có thể gõ tên hay số điện thoại khách vào đó.
package receipt

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
)

const (
	// Khách trong quán thường chung một IP, nên giới hạn đủ rộng cho nhiều người cùng mở. Mã có 128 bit ngẫu nhiên nên
	// không đoán được; giới hạn chỉ để một máy không làm database bận.
	viewsPerIP    = 60
	viewWindow    = time.Minute
	maxTrackedIPs = 10_000
)

var (
	//go:embed page.html
	pageHTML string
	// Màu, cỡ chữ và khoảng cách theo design-system/coffee-pos/MASTER.md.
	//go:embed style.css
	style string

	page = template.Must(template.New("").Funcs(template.FuncMap{
		"style": func() template.CSS { return template.CSS(style) }, //nolint:gosec // file nhúng sẵn, không có dữ liệu người dùng
		"money": money,
	}).Parse(pageHTML))

	// Chỉ cho đúng đoạn style của trang; script, ảnh, font và mọi thứ khác đều bị chặn.
	contentPolicy = func() string {
		hash := sha256.Sum256([]byte(style))
		return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(hash[:]) +
			"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	}()

	// Phải khớp ràng buộc của orders.receipt_token.
	tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

	// Việt Nam không đổi giờ, nên không cần dữ liệu múi giờ của máy.
	vietnam = time.FixedZone("ICT", 7*60*60)
)

type message struct {
	Title, Text string
}

var (
	notFound    = message{"Không tìm thấy hóa đơn", "Hãy quét lại mã QR trên hóa đơn, hoặc hỏi nhân viên của quán."}
	tooMany     = message{"Mở quá nhiều lần", "Vui lòng chờ một phút rồi thử lại."}
	unavailable = message{"Chưa mở được hóa đơn", "Vui lòng thử lại sau ít phút."}
)

type handler struct {
	pool     *pgxpool.Pool
	logger   *slog.Logger
	clientIP func(context.Context) netip.Addr
	limiter  *limiter
}

// Handler trả trang hóa đơn của đơn đã thanh toán. Nó phải được gắn vào đường dẫn có {token}, như GET /r/{token}.
// clientIP cho biết IP của khách từ context của yêu cầu, để giới hạn số lần mở.
func Handler(pool *pgxpool.Pool, logger *slog.Logger, clientIP func(context.Context) netip.Addr) http.Handler {
	return &handler{pool, logger, clientIP, newLimiter(viewsPerIP, maxTrackedIPs, viewWindow)}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// Mã sai dạng không hỏi database, nên không tính vào giới hạn: cả quán thường chung một IP công khai.
	token := r.PathValue("token")
	if !tokenPattern.MatchString(token) {
		h.write(w, r, http.StatusNotFound, "message", notFound)
		return
	}
	if wait, ok := h.limiter.allow(h.clientIP(ctx)); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		h.write(w, r, http.StatusTooManyRequests, "message", tooMany)
		return
	}
	data, err := h.read(ctx, token)
	switch {
	case err == nil:
		h.write(w, r, http.StatusOK, "receipt", data)
	case errors.Is(err, pgx.ErrNoRows):
		h.write(w, r, http.StatusNotFound, "message", notFound)
	default:
		status := http.StatusInternalServerError
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || db.IsUnavailable(err) {
			status = http.StatusServiceUnavailable
		}
		// Khách đóng trang giữa chừng thì không phải lỗi.
		if !errors.Is(err, context.Canceled) {
			h.logger.ErrorContext(ctx, "không đọc được hóa đơn", "request_id", audit.RequestIDFrom(ctx), "error", err)
		}
		h.write(w, r, status, "message", unavailable)
	}
}

func (h *handler) write(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	var body bytes.Buffer
	if err := page.ExecuteTemplate(&body, name, data); err != nil {
		// Mẫu và dữ liệu đều do server tạo, nên lỗi ở đây là lỗi lập trình.
		panic(fmt.Sprintf("trang hóa đơn: %v", err))
	}
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Content-Length", strconv.Itoa(body.Len()))
	header.Set("Content-Security-Policy", contentPolicy)
	// no-transform để CDN không chèn hay sửa gì trong trang.
	header.Set("Cache-Control", "no-store, no-transform")
	// Đường dẫn là bí mật, không gửi nó cho trang khác.
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex, nofollow")
	header.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = body.WriteTo(w)
	}
}

type receipt struct {
	ShopName, Address, Phone, Footer string

	Number                    string
	PaidAt                    string
	Subtotal, Discount, Total int64
	Method                    string
	Demo                      bool
	Items                     []item
}

type item struct {
	Name, Variant    string
	UnitPrice, Total int64
	Quantity         int
	Modifiers        []modifier
}

type modifier struct {
	Group string `json:"group"`
	Name  string `json:"name"`
	Price int64  `json:"price"`
}

// read trả về pgx.ErrNoRows khi không có đơn đã thanh toán nào mang mã này. Đơn đã trả không đổi nữa, nên hai câu đọc
// không cần chung một transaction.
func (h *handler) read(ctx context.Context, token string) (receipt, error) {
	var (
		r      receipt
		number int
		method string
		paidAt time.Time
	)
	err := h.pool.QueryRow(ctx, `SELECT s.shop_name, s.address, s.phone, s.receipt_footer,
			o.number, o.subtotal, o.discount, o.total, p.method, p.demo, p.paid_at
		FROM orders o JOIN payments p ON p.order_id = o.id CROSS JOIN settings s
		WHERE o.receipt_token = $1 AND o.payment_status = 'PAID'`, token).
		Scan(&r.ShopName, &r.Address, &r.Phone, &r.Footer,
			&number, &r.Subtotal, &r.Discount, &r.Total, &method, &r.Demo, &paidAt)
	if err != nil {
		return receipt{}, err
	}
	r.Address, r.Phone, r.Footer = strings.TrimSpace(r.Address), strings.TrimSpace(r.Phone), strings.TrimSpace(r.Footer)
	r.Number = fmt.Sprintf("%03d", number)
	r.PaidAt = paidAt.In(vietnam).Format("15:04 02/01/2006")
	r.Method = "Tiền mặt"
	if method == "transfer" {
		r.Method = "Chuyển khoản"
	}

	rows, err := h.pool.Query(ctx, `SELECT i.product_name, i.variant_name, i.unit_price, i.total, i.quantity,
			(SELECT coalesce(jsonb_agg(jsonb_build_object('group', m.group_name, 'name', m.name, 'price', m.price)
				ORDER BY m.position), '[]') FROM order_item_modifiers m WHERE m.order_item_id = i.id)
		FROM order_items i JOIN orders o ON o.id = i.order_id
		WHERE o.receipt_token = $1 ORDER BY i.position`, token)
	if err != nil {
		return receipt{}, err
	}
	r.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (i item, err error) {
		err = row.Scan(&i.Name, &i.Variant, &i.UnitPrice, &i.Total, &i.Quantity, &i.Modifiers)
		return i, err
	})
	return r, err
}

// money viết số tiền không âm như 35.000đ.
func money(n int64) string {
	digits := strconv.FormatInt(n, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	return digits + "đ"
}
