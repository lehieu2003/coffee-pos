-- Không sửa file này sau khi đã merge; thay đổi schema bằng migration mới.
-- Giới hạn độ dài và giá trị phải khớp api/openapi.yaml.
-- Tiền là VND. Tối đa 100.000.000.000.000 là giới hạn của schema Amount.

-- +goose Up

-- Thông tin quán. Luôn có đúng một dòng.
CREATE TABLE settings (
  -- Để nhật ký có entity_id.
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  singleton boolean NOT NULL DEFAULT true CONSTRAINT settings_singleton_key UNIQUE CHECK (singleton),
  shop_name text NOT NULL CHECK (char_length(shop_name) BETWEEN 1 AND 100 AND shop_name = btrim(shop_name)),
  address text NOT NULL DEFAULT '' CHECK (char_length(address) <= 200),
  phone text NOT NULL DEFAULT '' CHECK (phone ~ '^[0-9+(). -]{0,30}$'),
  receipt_footer text NOT NULL DEFAULT '' CHECK (char_length(receipt_footer) <= 300),
  -- Không có đường dẫn và dấu / ở cuối, để nối thẳng với receipt_path.
  public_url text NOT NULL DEFAULT ''
    CHECK (public_url ~ '^(https://[A-Za-z0-9.-]+(:[0-9]{1,5})?)?$' AND char_length(public_url) <= 200),
  version bigint NOT NULL DEFAULT 1 CHECK (version >= 1)
);

INSERT INTO settings (shop_name) VALUES ('Coffee POS');

CREATE TABLE shifts (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  status text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'COUNTING', 'CLOSED')),
  opening_cash bigint NOT NULL CHECK (opening_cash BETWEEN 0 AND 100000000000000),
  opened_by uuid NOT NULL REFERENCES users,
  -- clock_timestamp() ở mọi bảng tiền: now() là giờ bắt đầu transaction, có thể trước lúc lấy được khóa.
  opened_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  closed_by uuid REFERENCES users,
  closed_at timestamptz,
  note text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
  CONSTRAINT shifts_closed_check
    CHECK ((status = 'CLOSED') = (closed_by IS NOT NULL) AND (status = 'CLOSED') = (closed_at IS NOT NULL))
);

-- Quán có một két, nên chỉ một ca chưa chốt.
CREATE UNIQUE INDEX shifts_one_unclosed_key ON shifts ((true)) WHERE status <> 'CLOSED';
CREATE INDEX shifts_opened_at_idx ON shifts (opened_at);

CREATE TABLE shift_movements (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  shift_id uuid NOT NULL REFERENCES shifts,
  kind text NOT NULL CHECK (kind IN ('in', 'out')),
  amount bigint NOT NULL CHECK (amount BETWEEN 1 AND 100000000000000),
  reason text NOT NULL CHECK (char_length(reason) <= 200 AND btrim(reason) <> ''),
  created_by uuid NOT NULL REFERENCES users,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX shift_movements_shift_id_idx ON shift_movements (shift_id);

CREATE TABLE shift_counts (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  shift_id uuid NOT NULL REFERENCES shifts,
  counted_cash bigint NOT NULL CHECK (counted_cash BETWEEN 0 AND 100000000000000),
  counted_by uuid NOT NULL REFERENCES users,
  counted_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX shift_counts_shift_id_idx ON shift_counts (shift_id);

-- Mã đơn cuối cùng đã cấp trong ngày.
CREATE TABLE order_counters (
  business_day date PRIMARY KEY,
  last_number integer NOT NULL CHECK (last_number >= 1)
);

CREATE TABLE orders (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  business_day date NOT NULL,
  number integer NOT NULL CHECK (number >= 1),
  -- Bước 3 thêm các trạng thái pha chế.
  status text NOT NULL CHECK (status IN ('PENDING_PAYMENT', 'PAID', 'CANCELLED')),
  payment_status text NOT NULL CHECK (payment_status IN ('UNPAID', 'PAID')),
  subtotal bigint NOT NULL CHECK (subtotal BETWEEN 0 AND 100000000000000),
  discount bigint NOT NULL DEFAULT 0 CHECK (discount >= 0),
  total bigint NOT NULL,
  -- 128 bit ngẫu nhiên dạng base64url. Ai có mã này xem được hóa đơn, nên không ghi vào log.
  receipt_token text COLLATE "C" NOT NULL CONSTRAINT orders_receipt_token_key UNIQUE CHECK (receipt_token ~ '^[A-Za-z0-9_-]{22}$'),
  cancel_reason text,
  created_by uuid NOT NULL REFERENCES users,
  -- Không có mặc định: server lấy giờ một lần rồi dùng cho cả created_at và business_day.
  created_at timestamptz NOT NULL,
  CONSTRAINT orders_number_key UNIQUE (business_day, number),
  CONSTRAINT orders_total_check CHECK (total = subtotal - discount AND total >= 0),
  CONSTRAINT orders_paid_check
    CHECK ((payment_status = 'UNPAID') = (status IN ('PENDING_PAYMENT', 'CANCELLED'))),
  CONSTRAINT orders_cancel_reason_check CHECK (
    (status = 'CANCELLED') = (cancel_reason IS NOT NULL) AND char_length(cancel_reason) <= 200 AND btrim(cancel_reason) <> ''),
  CONSTRAINT orders_business_day_check CHECK (business_day = (created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date)
);

-- Còn đơn chờ thanh toán thì chưa đếm két được.
CREATE INDEX orders_pending_idx ON orders (business_day, number) WHERE status = 'PENDING_PAYMENT';

-- Tên và giá là bản chép lúc tạo đơn, không đọc lại từ menu.
CREATE TABLE order_items (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  order_id uuid NOT NULL REFERENCES orders,
  position integer NOT NULL CHECK (position BETWEEN 0 AND 49),
  variant_id uuid NOT NULL REFERENCES product_variants,
  product_name text NOT NULL CHECK (char_length(product_name) BETWEEN 1 AND 100),
  variant_name text NOT NULL CHECK (char_length(variant_name) BETWEEN 1 AND 100),
  -- Đã gồm giá các tùy chọn.
  unit_price bigint NOT NULL CHECK (unit_price BETWEEN 0 AND 10100000000),
  quantity integer NOT NULL CHECK (quantity BETWEEN 1 AND 99),
  note text NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
  discount bigint NOT NULL DEFAULT 0 CHECK (discount >= 0),
  total bigint NOT NULL,
  CONSTRAINT order_items_position_key UNIQUE (order_id, position),
  CONSTRAINT order_items_total_check CHECK (total = unit_price * quantity - discount AND total >= 0)
);

CREATE TABLE order_item_modifiers (
  order_item_id uuid NOT NULL REFERENCES order_items,
  position integer NOT NULL CHECK (position BETWEEN 0 AND 99),
  modifier_id uuid NOT NULL REFERENCES modifiers,
  group_name text NOT NULL CHECK (char_length(group_name) BETWEEN 1 AND 100),
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
  price bigint NOT NULL CHECK (price BETWEEN 0 AND 100000000),
  PRIMARY KEY (order_item_id, position),
  CONSTRAINT order_item_modifiers_modifier_id_key UNIQUE (order_item_id, modifier_id)
);

CREATE TABLE payments (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  -- Mỗi đơn trả đủ một lần.
  order_id uuid NOT NULL CONSTRAINT payments_order_id_key UNIQUE REFERENCES orders,
  shift_id uuid NOT NULL REFERENCES shifts,
  method text NOT NULL CHECK (method IN ('cash', 'transfer')),
  -- Không có mặc định, để không nơi nào quên ghi thanh toán demo.
  demo boolean NOT NULL,
  amount bigint NOT NULL CHECK (amount BETWEEN 0 AND 100000000000000),
  -- Tiền khách đưa. Tiền thừa là tendered - amount.
  tendered bigint,
  confirmed_by uuid NOT NULL REFERENCES users,
  paid_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  CONSTRAINT payments_demo_check CHECK (NOT demo OR method = 'transfer'),
  CONSTRAINT payments_tendered_check CHECK (
    (method = 'cash') = (tendered IS NOT NULL) AND tendered >= amount AND tendered <= 100000000000000)
);

CREATE INDEX payments_shift_id_idx ON payments (shift_id);

-- Kết quả của các việc ghi có Idempotency-Key, lưu cùng transaction với việc đó.
CREATE TABLE idempotency_keys (
  actor_id uuid NOT NULL REFERENCES users,
  key uuid NOT NULL,
  operation text NOT NULL CHECK (operation <> ''),
  -- SHA-256 của nội dung yêu cầu.
  request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
  response jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY (actor_id, key)
);

CREATE INDEX idempotency_keys_created_at_idx ON idempotency_keys (created_at);

-- Dùng cho bảng tiền chỉ ghi thêm, và để không xóa được dòng của settings.
-- +goose StatementBegin
CREATE FUNCTION reject_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% không được %', TG_TABLE_NAME, TG_OP;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER payments_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON payments
  FOR EACH STATEMENT EXECUTE FUNCTION reject_change();
CREATE TRIGGER shift_movements_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON shift_movements
  FOR EACH STATEMENT EXECUTE FUNCTION reject_change();
CREATE TRIGGER shift_counts_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON shift_counts
  FOR EACH STATEMENT EXECUTE FUNCTION reject_change();
CREATE TRIGGER settings_keep_row
  BEFORE DELETE OR TRUNCATE ON settings
  FOR EACH STATEMENT EXECUTE FUNCTION reject_change();

-- Không có hoàn tiền: đơn đã có thanh toán không sang CANCELLED, và đơn đã hủy không nhận thanh toán.
-- Lúc trigger chạy, dòng của đơn đã bị khóa, nên câu SELECT thấy thanh toán vừa commit.
-- +goose StatementBegin
CREATE FUNCTION orders_reject_cancel_paid() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT FROM payments WHERE order_id = NEW.id) THEN
    RAISE EXCEPTION 'đơn % đã có thanh toán, không hủy được', NEW.id;
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER orders_reject_cancel_paid
  BEFORE UPDATE ON orders
  FOR EACH ROW WHEN (NEW.status = 'CANCELLED')
  EXECUTE FUNCTION orders_reject_cancel_paid();

-- Khóa ngoại chỉ khóa mã của đơn, không chặn việc hủy đang chạy cùng lúc, nên phải khóa cả dòng rồi mới đọc trạng thái.
-- +goose StatementBegin
CREATE FUNCTION payments_reject_cancelled_order() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  order_status text;
BEGIN
  SELECT status INTO order_status FROM orders WHERE id = NEW.order_id FOR NO KEY UPDATE;
  IF order_status = 'CANCELLED' THEN
    RAISE EXCEPTION 'đơn % đã hủy, không thu tiền được', NEW.order_id;
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER payments_reject_cancelled_order
  BEFORE INSERT ON payments
  FOR EACH ROW EXECUTE FUNCTION payments_reject_cancelled_order();
