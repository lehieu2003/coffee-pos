-- Không sửa file này sau khi đã merge; thay đổi schema bằng migration mới.

-- +goose Up

-- now() là giờ bắt đầu transaction. Transaction phải chờ khóa sẽ ghi nhật ký với giờ cũ hơn việc đã xảy ra trước nó.
ALTER TABLE audit_logs ALTER COLUMN created_at SET DEFAULT clock_timestamp();
