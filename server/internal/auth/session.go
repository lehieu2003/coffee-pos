package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
)

const sessionLifetime = 12 * time.Hour

// Principal là nhân viên đang gọi API. Roles xếp theo tên.
type Principal struct {
	StaffID     uuid.UUID
	Username    string
	DisplayName string
	Roles       []string
}

// Can cho biết nhân viên có quyền p không.
func (p Principal) Can(permission Permission) bool {
	return slices.Contains(PermissionsFor(p.Roles), permission)
}

// Session là một phiên đăng nhập còn hiệu lực.
type Session struct {
	ID        uuid.UUID
	Principal Principal
}

type sessionKey struct{}

// WithSession gắn phiên vào ctx, kèm người thực hiện cho nhật ký.
func WithSession(ctx context.Context, s Session) context.Context {
	return audit.WithActor(context.WithValue(ctx, sessionKey{}, s), s.Principal.StaffID)
}

// PrincipalFrom trả về nhân viên đang gọi API; false khi yêu cầu chưa đăng nhập.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	s, ok := ctx.Value(sessionKey{}).(Session)
	return s.Principal, ok
}

// ErrUnauthenticated là lỗi khi thiếu phiên hoặc phiên không còn hiệu lực.
var ErrUnauthenticated error = apierr.Error{
	Status: http.StatusUnauthorized, Code: apierr.CodeUnauthenticated,
	Message: "Phiên đăng nhập không còn hiệu lực, vui lòng đăng nhập lại",
}

// RevokeSessions làm mọi phiên của nhân viên mất hiệu lực. Khi khóa tài khoản hoặc đặt lại mật khẩu, phải sửa
// dòng users trước rồi mới gọi hàm này trong cùng tx, để một lần đăng nhập đang chạy không tạo được phiên mới.
func RevokeSessions(ctx context.Context, tx pgx.Tx, staffID uuid.UUID) error {
	_, err := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id = $1", staffID)
	return err
}

// Cleanup xóa phiên hết hạn và các lần nhập sai không còn được tính.
func Cleanup(ctx context.Context, pool *pgxpool.Pool) error {
	_, sessionsErr := pool.Exec(ctx, "DELETE FROM sessions WHERE expires_at <= now()")
	_, attemptsErr := pool.Exec(ctx, "DELETE FROM login_attempts WHERE created_at <= now() - $1::interval", attemptWindow)
	return errors.Join(sessionsErr, attemptsErr)
}

// Authenticate tìm phiên của token. Vai trò và trạng thái khóa đọc từ database ở mỗi lần gọi.
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	var session Session
	p := &session.Principal
	err := s.pool.QueryRow(ctx, `SELECT s.id, u.id, u.username, u.display_name,
			ARRAY(SELECT role FROM user_roles WHERE user_id = u.id ORDER BY role)
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.active`, hashToken(token)).
		Scan(&session.ID, &p.StaffID, &p.Username, &p.DisplayName, &p.Roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthenticated
	}
	return session, err
}

// Logout xóa phiên trong ctx.
func (s *Service) Logout(ctx context.Context) error {
	session, ok := ctx.Value(sessionKey{}).(Session)
	if !ok {
		return ErrUnauthenticated
	}
	_, err := s.pool.Exec(ctx, "DELETE FROM sessions WHERE id = $1", session.ID)
	return err
}

func newToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
