// Package auth lo mật khẩu, phiên đăng nhập và quyền của nhân viên.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
)

const (
	maxAttempts   = 5   // theo cặp tên và IP
	maxIPAttempts = 100 // theo IP trên mọi tên, đủ cao cho cả quán dùng chung một IP
	attemptWindow = 15 * time.Minute

	kindLogin          = "login"
	kindChangePassword = "change_password"
)

// Service đăng nhập, đăng xuất và đổi mật khẩu. Một tiến trình chỉ nên có một Service, vì giới hạn theo IP nằm trong đó.
type Service struct {
	pool   *pgxpool.Pool
	hasher *Hasher
	ips    *ipLimiter
	locks  keyedLimiter[string]
}

// NewService tạo Service dùng pool và hasher.
func NewService(pool *pgxpool.Pool, hasher *Hasher) *Service {
	return &Service{
		pool:   pool,
		hasher: hasher,
		ips:    newIPLimiter(loginsPerIP, maxTrackedIPs, loginIPWait),
		locks:  newKeyedLimiter[string](1, 0),
	}
}

// LoginResult là phiên vừa tạo. Token là bí mật và không lưu ở đâu trên server.
type LoginResult struct {
	Token     string
	ExpiresAt time.Time
	Principal Principal
}

func invalidCredentials(message, field string, status int) error {
	return apierr.Error{Status: status, Code: apierr.CodeInvalidCredentials, Message: message, Field: field}
}

var (
	errLogin = invalidCredentials("Tên đăng nhập hoặc mật khẩu không đúng", "", http.StatusUnauthorized)
	// Không dùng 401 để app không hiểu nhầm là hết phiên.
	errCurrentPassword = invalidCredentials("Mật khẩu hiện tại không đúng", "current_password", http.StatusBadRequest)
)

// Login tạo phiên mới. Tên không tồn tại, mật khẩu sai và tài khoản bị khóa trả cùng một lỗi.
func (s *Service) Login(ctx context.Context, username, password string, ip netip.Addr) (LoginResult, error) {
	// Đứng trước mọi truy vấn và phép băm, để một IP không chiếm hết server.
	release, err := s.ips.acquire(ctx, ip)
	if err != nil {
		return LoginResult{}, err
	}
	defer release()

	username, ip = strings.ToLower(username), limitIP(ip)
	var (
		id   uuid.UUID
		hash string
	)
	err = s.limited(ctx, kindLogin, username, ip, func() (bool, error) {
		var active bool
		err := s.pool.QueryRow(ctx, "SELECT id, password_hash, active FROM users WHERE lower(username) = $1", username).
			Scan(&id, &hash, &active)
		if errors.Is(err, pgx.ErrNoRows) {
			hash = s.hasher.dummy
		} else if err != nil {
			return false, err
		}
		ok, err := s.hasher.verify(ctx, hash, password)
		return ok && active, err
	}, errLogin)
	if err != nil {
		return LoginResult{}, err
	}

	token, err := newToken()
	if err != nil {
		return LoginResult{}, err
	}
	result := LoginResult{Token: token}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Tài khoản có thể vừa bị khóa hoặc đổi mật khẩu trong lúc băm. FOR SHARE chờ thay đổi đó xong,
		// và bắt thay đổi đến sau phải chờ phiên này, nên RevokeSessions luôn thấy phiên.
		var err error
		result.Principal, err = lockPrincipal(ctx, tx,
			"SELECT username, display_name FROM users WHERE id = $1 AND active AND password_hash = $2 FOR SHARE", id, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return errLogin
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE login_attempts SET cleared = true
			WHERE kind = 'login' AND username = $1 AND ip = $2 AND NOT cleared`, username, ip); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO sessions (user_id, token_hash, expires_at)
			VALUES ($1, $2, now() + $3::interval) RETURNING expires_at`,
			id, hashToken(token), sessionLifetime).Scan(&result.ExpiresAt)
	})
	if err != nil {
		return LoginResult{}, err
	}
	return result, nil
}

// ChangePassword đổi mật khẩu của người đang đăng nhập và xóa mọi phiên khác của họ.
func (s *Service) ChangePassword(ctx context.Context, current, replacement string, ip netip.Addr) error {
	session, ok := ctx.Value(sessionKey{}).(Session)
	if !ok {
		return ErrUnauthenticated
	}
	id := session.Principal.StaffID

	var hash string
	err := s.limited(ctx, kindChangePassword, strings.ToLower(session.Principal.Username), limitIP(ip), func() (bool, error) {
		if err := s.pool.QueryRow(ctx, "SELECT password_hash FROM users WHERE id = $1", id).Scan(&hash); err != nil {
			return false, err
		}
		return s.hasher.verify(ctx, hash, current)
	}, errCurrentPassword)
	if err != nil {
		return err
	}
	replacementHash, err := s.hasher.Hash(ctx, replacement)
	if err != nil {
		return err
	}

	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Mật khẩu có thể vừa bị người khác đổi trong lúc băm.
		tag, err := tx.Exec(ctx, "UPDATE users SET password_hash = $1 WHERE id = $2 AND active AND password_hash = $3",
			replacementHash, id, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errCurrentPassword
		}
		if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id = $1 AND id <> $2", id, session.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{Action: "staff.change_password", EntityType: "staff", EntityID: id})
	})
}

// limited chạy check khi chưa quá số lần sai, và trả failed khi check trả false.
//
// Lần thử được ghi trước khi băm và xóa đi nếu không sai, nên dù nhiều yêu cầu hay nhiều tiến trình cùng chạy
// thì cũng không có quá maxAttempts lần đoán. Khóa trong tiến trình cho các yêu cầu cùng khóa chạy lần lượt,
// để những lần đăng nhập đúng cùng lúc không làm nhau bị chặn. Trong lúc chờ và băm không giữ kết nối nào.
func (s *Service) limited(
	ctx context.Context, kind, username string, ip netip.Addr, check func() (bool, error), failed error,
) error {
	key := kind + "\x00" + username
	if kind == kindLogin {
		key += "\x00" + ip.String()
	}
	unlock, err := s.locks.acquire(ctx, key)
	if err != nil {
		return err
	}
	defer unlock()

	attempt, err := s.reserveAttempt(ctx, kind, username, ip)
	if err != nil {
		return err
	}
	ok, err := check()
	if err == nil && !ok {
		return failed
	}
	// Vẫn xóa khi yêu cầu đã bị hủy, vì chưa biết mật khẩu có sai hay không.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, deleteErr := s.pool.Exec(cleanup, "DELETE FROM login_attempts WHERE id = $1", attempt)
	return errors.Join(err, deleteErr)
}

func (s *Service) reserveAttempt(ctx context.Context, kind, username string, ip netip.Addr) (id uuid.UUID, err error) {
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Khóa theo IP rồi theo tên, để tiến trình khác không đếm và ghi xen vào. Thứ tự cố định nên không khóa chéo.
		if kind == kindLogin {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "ip:"+ip.String()); err != nil {
				return err
			}
			var count int
			err := tx.QueryRow(ctx, `SELECT count(*) FROM login_attempts
				WHERE kind = 'login' AND ip = $1 AND created_at > now() - $2::interval`, ip, attemptWindow).Scan(&count)
			if err != nil {
				return err
			}
			if count >= maxIPAttempts {
				return tooManyAttempts("Có quá nhiều lần đăng nhập sai từ mạng này, vui lòng thử lại sau 15 phút")
			}
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", kind+":"+username); err != nil {
			return err
		}
		// Đổi mật khẩu đã cần token, nên tính theo nhân viên; đổi IP không được thêm lượt.
		var count int
		err := tx.QueryRow(ctx, `SELECT count(*) FROM login_attempts
			WHERE kind = $1 AND username = $2 AND (ip = $3 OR kind = 'change_password')
				AND NOT cleared AND created_at > now() - $4::interval`, kind, username, ip, attemptWindow).Scan(&count)
		if err != nil {
			return err
		}
		if count >= maxAttempts {
			return tooManyAttempts("Nhập sai quá nhiều lần, vui lòng thử lại sau 15 phút")
		}
		return tx.QueryRow(ctx, "INSERT INTO login_attempts (kind, username, ip) VALUES ($1, $2, $3) RETURNING id",
			kind, username, ip).Scan(&id)
	})
	return id, err
}

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{2,50}$`)

// CreateManager tạo tài khoản quản lý từ lệnh trên server. Tên đã có thì báo lỗi và không đổi gì.
// Giới hạn phải khớp StaffCreate trong api/openapi.yaml.
func CreateManager(ctx context.Context, pool *pgxpool.Pool, username, displayName, password string) error {
	return createManager(ctx, pool, passwords, username, displayName, password)
}

func createManager(ctx context.Context, pool *pgxpool.Pool, hasher *Hasher, username, displayName, password string) error {
	username, displayName = strings.TrimSpace(username), strings.TrimSpace(displayName)
	password = NormalizePassword(password)
	if !usernamePattern.MatchString(username) {
		return errors.New("tên đăng nhập phải có 2–50 ký tự, chỉ gồm chữ không dấu, số và các dấu . _ -")
	}
	if n := utf8.RuneCountInString(displayName); n < 1 || n > 100 || !validText(displayName) {
		return errors.New("tên hiển thị phải có 1–100 ký tự")
	}
	if n := utf8.RuneCountInString(password); n < 10 || n > 128 {
		return errors.New("mật khẩu phải có 10–128 ký tự")
	}
	if !validText(password) {
		return errors.New("mật khẩu có ký tự không nhập được khi đăng nhập")
	}

	hash, err := hasher.Hash(ctx, password)
	if err != nil {
		return err
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, "INSERT INTO users (username, display_name, password_hash) VALUES ($1, $2, $3) RETURNING id",
			username, displayName, hash).Scan(&id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "users_username_key" {
			return fmt.Errorf("tên đăng nhập %q đã có, không thay đổi gì", username)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO user_roles (user_id, role) VALUES ($1, 'manager')", id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			Action: "staff.create", EntityType: "staff", EntityID: id,
			After: map[string]any{
				"username": username, "display_name": displayName, "roles": []string{"manager"}, "active": true,
			},
		})
	})
}

// validText cho biết chuỗi gửi được qua JSON và lưu được trong PostgreSQL.
func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
