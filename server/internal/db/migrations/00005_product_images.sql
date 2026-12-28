-- Không sửa file này sau khi đã merge; thay đổi schema bằng migration mới.

-- +goose Up

-- Ảnh nằm trong database để bản sao lưu luôn gồm cả ảnh. Bảng riêng, để đọc menu không bao giờ đọc nội dung ảnh.
-- Mỗi món có tối đa một ảnh. Đổi ảnh là xóa dòng cũ và thêm dòng mới, nên nội dung của một id không bao giờ đổi.
CREATE TABLE product_images (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  product_id uuid NOT NULL REFERENCES products CONSTRAINT product_images_product_id_key UNIQUE,
  -- JPEG do server mã hóa lại, không bao giờ là file gốc.
  content bytea NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 2097152),
  created_at timestamptz NOT NULL DEFAULT now()
);

-- JPEG không nén thêm được, nên không tốn công thử.
ALTER TABLE product_images ALTER COLUMN content SET STORAGE EXTERNAL;
