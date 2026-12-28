// Package idempotency chạy một việc ghi đúng một lần cho mỗi Idempotency-Key.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
)

// retention là thời gian giữ khóa đã hứa trong hợp đồng.
const retention = 7 * 24 * time.Hour

var errConflict = apierr.Error{
	Status: http.StatusConflict, Code: apierr.CodeIdempotencyConflict,
	Message: "Yêu cầu này đã được gửi trước đó với nội dung khác",
}

// Do chạy fn trong một transaction và lưu kết quả vào idempotency_keys trong cùng transaction đó. Gọi lại với cùng khóa
// và cùng nội dung thì trả đúng kết quả cũ mà không chạy fn; khác operation hoặc request thì trả idempotency_conflict. fn trả lỗi
// thì mọi thay đổi bị bỏ và khóa vẫn dùng được. Yêu cầu đến khi yêu cầu cùng khóa đang chạy thì chờ nó xong.
//
// Cách dùng:
//   - ctx phải có phiên đăng nhập. Khóa tính riêng theo nhân viên.
//   - Do không kiểm tra quyền: người gọi phải kiểm tra trước ở mọi lần gọi, vì kết quả cũ được trả mà không chạy fn.
//     Router của httpapi đã làm việc này.
//   - operation là operationId trong hợp đồng. Mỗi operation chỉ có một mã HTTP khi thành công, nên trả lại kết quả cũ
//     cũng có đúng mã đó.
//   - request là mọi thứ quyết định kết quả, gồm cả id trong đường dẫn, đã chuẩn hóa. Nó được so bằng JSON, nên khi thêm
//     trường thì dùng omitempty, để yêu cầu gửi lại ngay sau khi cập nhật server không bị coi là khác.
//   - T phải đổi sang JSON rồi đọc lại được. Lần đầu cũng trả bản đã đọc lại, nên mọi lần đều giống nhau. Kết quả nằm trong
//     database ít nhất 7 ngày: không để mật khẩu hay token phiên trong đó, và chỉ thêm trường chứ không đổi nghĩa trường cũ.
//   - fn làm mọi việc ghi qua tx nhận được, và tự kiểm tra trạng thái bên trong tx. Không kiểm tra trước khi gọi Do những gì
//     có thể đã đổi từ lần đầu, như trạng thái đơn hoặc cấu hình, nếu không yêu cầu gửi lại sẽ bị từ chối.
//   - Lỗi db.ErrCommitUnclear nghĩa là chưa rõ đã ghi hay chưa: đừng đổi nó thành lỗi "chưa ghi". App gửi lại cùng khóa để biết.
func Do[T any](
	ctx context.Context, pool *pgxpool.Pool, key uuid.UUID, operation string, request any, fn func(pgx.Tx) (T, error),
) (T, error) {
	var result T
	principal, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return result, auth.ErrUnauthenticated
	}
	content, err := json.Marshal(request)
	if err != nil {
		return result, fmt.Errorf("đổi yêu cầu %s sang JSON: %w", operation, err)
	}
	hash := sha256.Sum256(content)

	var response []byte
	err = db.InTx(ctx, pool, func(tx pgx.Tx) error {
		// Khóa này được lấy trước mọi khóa khác. Yêu cầu đang chờ nó không giữ dòng nào, nên không gây deadlock.
		// Hai khóa khác nhau mà trùng mã băm thì chỉ phải chờ nhau.
		_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", principal.StaffID.String()+key.String())
		if err != nil {
			return err
		}
		// Câu lệnh riêng, để thấy những gì vừa commit trong lúc chờ.
		var (
			oldOperation string
			oldHash      []byte
		)
		err = tx.QueryRow(ctx, "SELECT operation, request_hash, response FROM idempotency_keys WHERE actor_id = $1 AND key = $2",
			principal.StaffID, key).Scan(&oldOperation, &oldHash, &response)
		if err == nil {
			if oldOperation != operation || !bytes.Equal(oldHash, hash[:]) {
				return errConflict
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		value, err := fn(tx)
		if err != nil {
			return err
		}
		if response, err = json.Marshal(value); err != nil {
			return fmt.Errorf("đổi kết quả %s sang JSON: %w", operation, err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO idempotency_keys (actor_id, key, operation, request_hash, response)
			VALUES ($1, $2, $3, $4, $5)`, principal.StaffID, key, operation, hash[:], response)
		return err
	})
	if err != nil {
		return result, err
	}
	if err := json.Unmarshal(response, &result); err != nil {
		return result, fmt.Errorf("đọc kết quả đã lưu của %s: %w", operation, err)
	}
	return result, nil
}

// Cleanup xóa các khóa cũ hơn 7 ngày.
func Cleanup(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "DELETE FROM idempotency_keys WHERE created_at < now() - $1::interval", retention)
	return err
}
