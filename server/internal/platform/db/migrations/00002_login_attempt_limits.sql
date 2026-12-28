-- Không sửa file này sau khi đã merge; thay đổi schema bằng migration mới.

-- +goose Up

-- Đăng nhập đúng thì các lần sai trước đó không còn tính cho cặp tên và IP, nhưng vẫn tính vào tổng của IP.
-- Nếu xóa hẳn, người có một tài khoản đúng sẽ đăng nhập xen kẽ để dò tài khoản khác không giới hạn.
ALTER TABLE login_attempts ADD COLUMN cleared boolean NOT NULL DEFAULT false;

CREATE INDEX login_attempts_ip_idx ON login_attempts (ip, created_at) WHERE kind = 'login';
