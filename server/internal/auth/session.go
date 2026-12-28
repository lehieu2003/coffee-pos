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

// SessionFrom trả về phiên của yêu cầu; false khi yêu cầu chưa đăng nhập.
func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(Session)
	return s, ok
}

// PrincipalFrom trả về nhân viên đang gọi API; false khi yêu cầu chưa đăng nhập.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	s, ok := SessionFrom(ctx)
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

// ClearAttempts bỏ giới hạn do nhập sai mật khẩu của nhân viên, cả khi đăng nhập lẫn khi đổi mật khẩu. Các lần sai vẫn
// tính vào tổng của IP.
func ClearAttempts(ctx context.Context, tx pgx.Tx, staffID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE login_attempts SET cleared = true
		WHERE username = (SELECT lower(username) FROM users WHERE id = $1) AND NOT cleared`, staffID)
	return err
}

// Reauthenticate kiểm tra phiên trong ctx vẫn còn hiệu lực và trả về người gọi với vai trò mới nhất. Phiên và tài khoản
// bị khóa đến hết tx, nên việc thu hồi đến sau phải chờ tx xong. Dùng cho thao tác nhạy cảm có thể chạy rất lâu sau
// bước xác thực của httpapi.
func Reauthenticate(ctx context.Context, tx pgx.Tx) (Principal, error) {
	session, ok := SessionFrom(ctx)
	if !ok {
		return Principal{}, ErrUnauthenticated
	}
	p, err := lockPrincipal(ctx, tx, "SELECT username, display_name FROM users WHERE id = $1 AND active FOR NO KEY UPDATE",
		session.Principal.StaffID)
	if err == nil {
		// Khóa users trước sessions, như ChangePassword, để không khóa chéo. Không dùng now() vì nó là giờ bắt đầu tx.
		var id uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM sessions
			WHERE id = $1 AND user_id = $2 AND expires_at > clock_timestamp() FOR KEY SHARE`, session.ID, p.StaffID).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrUnauthenticated
	}
	return p, err
}

// lockPrincipal khóa dòng users bằng query, rồi mới đọc vai trò. Nếu đọc trong cùng một câu thì khi phải chờ khóa,
// vai trò là của lúc trước khi chờ.
func lockPrincipal(ctx context.Context, tx pgx.Tx, query string, id uuid.UUID, args ...any) (Principal, error) {
	p := Principal{StaffID: id}
	if err := tx.QueryRow(ctx, query, append([]any{id}, args...)...).Scan(&p.Username, &p.DisplayName); err != nil {
		return Principal{}, err
	}
	err := tx.QueryRow(ctx, "SELECT ARRAY(SELECT role FROM user_roles WHERE user_id = $1 ORDER BY role)", id).Scan(&p.Roles)
	return p, err
}

// Cleanup xóa phiên hết hạn và các lần nhập sai không còn được tính. Dòng đang bị khóa thì để lần sau: nếu chờ, nó có
// thể khóa chéo với RevokeSessions, vì hai bên khóa các dòng theo thứ tự khác nhau.
func Cleanup(ctx context.Context, pool *pgxpool.Pool) error {
	_, sessionsErr := pool.Exec(ctx, `DELETE FROM sessions WHERE id IN
		(SELECT id FROM sessions WHERE expires_at <= now() FOR UPDATE SKIP LOCKED)`)
	_, attemptsErr := pool.Exec(ctx, `DELETE FROM login_attempts WHERE id IN
		(SELECT id FROM login_attempts WHERE created_at <= now() - $1::interval FOR UPDATE SKIP LOCKED)`, attemptWindow)
	return errors.Join(sessionsErr, attemptsErr)
}

// Authenticate tìm phiên của token. Vai trò và trạng thái khóa đọc từ database ở mỗi lần gọi.
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	return s.findSession(ctx, "s.token_hash = $1", hashToken(token))
}

// Recheck đọc lại phiên trong ctx, cho việc kéo dài sau bước xác thực như luồng sự kiện. Phiên bị xóa hoặc hết hạn, hay tài
// khoản bị khóa, thì trả ErrUnauthenticated. Nó không khóa gì; việc ghi nhạy cảm thì dùng Reauthenticate.
func (s *Service) Recheck(ctx context.Context) (Principal, error) {
	session, ok := SessionFrom(ctx)
	if !ok {
		return Principal{}, ErrUnauthenticated
	}
	session, err := s.findSession(ctx, "s.id = $1", session.ID)
	return session.Principal, err
}

func (s *Service) findSession(ctx context.Context, where string, arg any) (Session, error) {
	var session Session
	p := &session.Principal
	err := s.pool.QueryRow(ctx, `SELECT s.id, u.id, u.username, u.display_name,
			ARRAY(SELECT role FROM user_roles WHERE user_id = u.id ORDER BY role)
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.expires_at > now() AND u.active AND `+where, arg).
		Scan(&session.ID, &p.StaffID, &p.Username, &p.DisplayName, &p.Roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthenticated
	}
	return session, err
}

// Logout xóa phiên trong ctx.
func (s *Service) Logout(ctx context.Context) error {
	session, ok := SessionFrom(ctx)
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
