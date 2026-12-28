// Package staff quản lý tài khoản nhân viên. Tài khoản chỉ bị khóa, không bị xóa.
package staff

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
)

const (
	manager = "manager"
	// lockKey là khóa chung của mọi thay đổi nhân viên, để chúng chạy lần lượt.
	lockKey = "staff"
	// Yêu cầu đang chờ khóa giữ một kết nối của pool, nên không được chờ lâu. Hết giờ thì httpapi trả 503.
	lockTimeout = 3 * time.Second
)

var (
	errForbidden = apierr.Error{
		Status: http.StatusForbidden, Code: apierr.CodeForbidden, Message: "Bạn không có quyền làm việc này",
	}
	errNotFound = apierr.Error{
		Status: http.StatusNotFound, Code: apierr.CodeNotFound, Message: "Không tìm thấy nhân viên này",
	}
	errDuplicateUsername = apierr.Error{
		Status: http.StatusConflict, Code: apierr.CodeDuplicateName, Field: "username",
		Message: "Tên đăng nhập này đã có, có thể ở một tài khoản đã khóa",
	}
	errLastManager = apierr.Error{
		Status: http.StatusConflict, Code: apierr.CodeLastManager,
		Message: "Không thể khóa hoặc bỏ vai trò của quản lý đang hoạt động cuối cùng",
	}
)

// Service quản lý nhân viên. Dữ liệu vào phải được kiểm tra theo hợp đồng trước.
type Service struct {
	pool        *pgxpool.Pool
	hash        func(ctx context.Context, password string) (string, error)
	lockTimeout time.Duration // thời gian chờ mỗi khóa; 0 là không giới hạn
}

// NewService tạo Service dùng pool và hasher.
func NewService(pool *pgxpool.Pool, hasher *auth.Hasher) *Service {
	return &Service{pool: pool, hash: hasher.Hash, lockTimeout: lockTimeout}
}

// Staff là một nhân viên. Roles xếp theo tên.
type Staff struct {
	ID          uuid.UUID
	Username    string
	DisplayName string
	Roles       []string
	Active      bool
}

func (s Staff) activeManager() bool { return s.Active && slices.Contains(s.Roles, manager) }

// auditValue là phần của nhân viên được ghi vào nhật ký, cùng dạng với auth.CreateManager.
func (s Staff) auditValue() map[string]any {
	return map[string]any{
		"username": s.Username, "display_name": s.DisplayName, "roles": s.Roles, "active": s.Active,
	}
}

// NewStaff là nhân viên cần tạo.
type NewStaff struct {
	Username    string
	DisplayName string
	Password    string
	Roles       []string
}

// Changes là các trường cần đổi. nil là giữ nguyên.
type Changes struct {
	DisplayName *string
	Roles       []string
	Active      *bool
}

const selectStaff = `SELECT id, username, display_name, active,
		ARRAY(SELECT role FROM user_roles WHERE user_id = users.id ORDER BY role)
	FROM users `

func scanStaff(row pgx.CollectableRow) (s Staff, err error) {
	err = row.Scan(&s.ID, &s.Username, &s.DisplayName, &s.Active, &s.Roles)
	return s, err
}

// List trả về mọi nhân viên, kể cả đã khóa, xếp theo tên hiển thị kiểu tiếng Việt rồi tên đăng nhập.
func (s *Service) List(ctx context.Context) ([]Staff, error) {
	rows, err := s.pool.Query(ctx, selectStaff+`ORDER BY display_name COLLATE "vi-x-icu", lower(username)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanStaff)
}

// Create thêm một nhân viên đang hoạt động.
func (s *Service) Create(ctx context.Context, in NewStaff) (Staff, error) {
	hash, err := s.hash(ctx, in.Password)
	if err != nil {
		return Staff{}, err
	}
	created := Staff{Username: in.Username, DisplayName: in.DisplayName, Roles: slices.Sorted(slices.Values(in.Roles)), Active: true}
	err = s.change(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "INSERT INTO users (username, display_name, password_hash) VALUES ($1, $2, $3) RETURNING id",
			created.Username, created.DisplayName, hash).Scan(&created.ID)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "users_username_key" {
			return errDuplicateUsername
		}
		if err != nil {
			return err
		}
		if err := setRoles(ctx, tx, created.ID, created.Roles); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			Action: "staff.create", EntityType: "staff", EntityID: created.ID, After: created.auditValue(),
		})
	})
	if err != nil {
		return Staff{}, err
	}
	return created, nil
}

// Update sửa, khóa hoặc mở khóa nhân viên id. Khóa thì mọi phiên của họ mất hiệu lực. Không có gì thay đổi thì
// không ghi gì, kể cả nhật ký.
func (s *Service) Update(ctx context.Context, id uuid.UUID, changes Changes) (Staff, error) {
	var after Staff
	err := s.change(ctx, func(tx pgx.Tx) error {
		before, err := lockStaff(ctx, tx, id)
		if err != nil {
			return err
		}
		after = before
		if changes.DisplayName != nil {
			after.DisplayName = *changes.DisplayName
		}
		if changes.Roles != nil {
			after.Roles = slices.Sorted(slices.Values(changes.Roles))
		}
		if changes.Active != nil {
			after.Active = *changes.Active
		}
		if after.DisplayName == before.DisplayName && after.Active == before.Active && slices.Equal(after.Roles, before.Roles) {
			return nil
		}

		if before.activeManager() && !after.activeManager() {
			var others bool
			err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM users u JOIN user_roles r ON r.user_id = u.id
				WHERE u.active AND r.role = $1 AND u.id <> $2)`, manager, id).Scan(&others)
			if err != nil {
				return err
			}
			if !others {
				return errLastManager
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE users SET display_name = $1, active = $2 WHERE id = $3",
			after.DisplayName, after.Active, id); err != nil {
			return err
		}
		if err := setRoles(ctx, tx, id, after.Roles); err != nil {
			return err
		}
		if !after.Active {
			if err := auth.RevokeSessions(ctx, tx, id); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.Entry{
			Action: "staff.update", EntityType: "staff", EntityID: id, Before: before.auditValue(), After: after.auditValue(),
		})
	})
	if err != nil {
		return Staff{}, err
	}
	return after, nil
}

// ResetPassword đổi mật khẩu của nhân viên id, làm mọi phiên của họ mất hiệu lực và bỏ giới hạn do nhập sai trước đó.
// Tài khoản đã khóa vẫn khóa.
func (s *Service) ResetPassword(ctx context.Context, id uuid.UUID, password string) error {
	hash, err := s.hash(ctx, password)
	if err != nil {
		return err
	}
	return s.change(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE users SET password_hash = $1 WHERE id = $2", hash, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFound
		}
		if err := auth.RevokeSessions(ctx, tx, id); err != nil {
			return err
		}
		if err := auth.ClearAttempts(ctx, tx, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{Action: "staff.reset_password", EntityType: "staff", EntityID: id})
	})
}

// change chạy fn trong một transaction, lần lượt với mọi thay đổi nhân viên khác.
//
// Người gọi được xác thực lại sau khi giữ khóa: từ lúc middleware kiểm tra, họ có thể đã bị khóa, bỏ vai trò hoặc
// mất phiên, nhất là khi phải chờ băm mật khẩu. Nếu không, người vừa bị thu hồi vẫn tạo kịp một quản lý khác.
func (s *Service) change(ctx context.Context, fn func(pgx.Tx) error) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('lock_timeout', $1, true)",
			strconv.FormatInt(s.lockTimeout.Milliseconds(), 10)); err != nil {
			return err
		}
		// Phải là một câu riêng, để các câu sau thấy thay đổi của người giữ khóa trước.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", lockKey); err != nil {
			return err
		}
		principal, err := auth.Reauthenticate(ctx, tx)
		if err != nil {
			return err
		}
		if !principal.Can(auth.StaffManage) {
			return errForbidden
		}
		return fn(tx)
	})
}

// lockStaff đọc nhân viên id và khóa dòng của họ, để chờ xong những lần đăng nhập đang tạo phiên.
func lockStaff(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Staff, error) {
	rows, err := tx.Query(ctx, selectStaff+"WHERE id = $1 FOR NO KEY UPDATE", id)
	if err != nil {
		return Staff{}, err
	}
	found, err := pgx.CollectExactlyOneRow(rows, scanStaff)
	if errors.Is(err, pgx.ErrNoRows) {
		return Staff{}, errNotFound
	}
	return found, err
}

func setRoles(ctx context.Context, tx pgx.Tx, id uuid.UUID, roles []string) error {
	if _, err := tx.Exec(ctx, "DELETE FROM user_roles WHERE user_id = $1 AND role <> ALL($2)", id, roles); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO user_roles (user_id, role) SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING", id, roles)
	return err
}
