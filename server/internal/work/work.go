// Package work là cổng chung để business ghi dữ liệu mà không biết database: transaction, chống trùng, nhật ký và lời
// báo thay đổi. platform/pgwork viết nó bằng PostgreSQL.
package work

import (
	"context"

	"github.com/google/uuid"
)

// Tx là những việc mọi use case làm được trong transaction của nó. business của mỗi module nhúng Tx vào cổng riêng, cùng
// những việc đọc, khóa và ghi mà nó cần. Những việc đó chỉ có ở cổng này, nên không gọi được bên ngoài transaction.
type Tx interface {
	// Record ghi nhật ký. Người thực hiện và mã yêu cầu lấy từ ctx.
	Record(ctx context.Context, e Entry) error
	// Notify báo một topic vừa đổi, khi và chỉ khi transaction commit. Chỉ gọi khi dữ liệu thật sự đổi, sau mọi việc có thể
	// phải chờ khóa: các transaction có lời báo commit lần lượt.
	Notify(ctx context.Context, topic string) error
}

// Runner chạy một việc ghi trong transaction.
type Runner[T Tx] interface {
	// InTx commit khi fn trả nil, và bỏ mọi thay đổi khi fn trả lỗi hoặc panic. Mất kết nối đúng lúc commit
	// thì chưa rõ đã ghi hay chưa: business trả nguyên lỗi lạ để transport phân biệt, không đổi nó sang mã khác.
	//
	// Trong fn chỉ dùng cổng nhận được. Gọi Store hay service khác tự mở transaction là chạy trên kết nối thứ hai: việc ghi
	// ở đó không bị bỏ khi fn trả lỗi, và nhiều yêu cầu cùng lúc sẽ giữ hết kết nối rồi chờ nhau.
	InTx(ctx context.Context, fn func(T) error) error
}

// OnceRunner chạy một việc ghi đúng một lần cho mỗi Idempotency-Key. R là kết quả, phải đổi sang JSON rồi đọc lại được.
type OnceRunner[T Tx, R any] interface {
	// Once chạy fn trong transaction như InTx và lưu kết quả cùng transaction đó. Khóa key được lấy trước mọi khóa của fn. Gọi
	// lại với cùng key, operation và request thì trả kết quả cũ mà không chạy fn; khác thì trả idempotency_conflict. fn theo
	// đúng quy tắc của InTx.
	//
	// ctx phải có phiên đăng nhập. operation là operationId trong hợp đồng, request là mọi thứ quyết định kết quả. Mọi kiểm
	// tra trên trạng thái có thể đã đổi từ lần đầu phải nằm trong fn, nếu không yêu cầu gửi lại sẽ bị từ chối.
	Once(ctx context.Context, key uuid.UUID, operation string, request any, fn func(T) (R, error)) (R, error)
}

// Entry là một thao tác trong nhật ký. Before và After được lưu dạng JSON, không được chứa mật khẩu hay mã băm;
// để nil khi không có.
type Entry struct {
	Action     string // như staff.create
	EntityType string // như staff
	EntityID   uuid.UUID
	Before     any
	After      any
	Reason     string
}

// Các topic của Notify, khớp với schema ChangeTopic của hợp đồng.
const (
	TopicMenu     = "menu"
	TopicOrders   = "orders"
	TopicSettings = "settings"
	TopicShifts   = "shifts"
)
