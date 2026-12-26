-- Không sửa file này sau khi đã merge; thay đổi schema bằng migration mới.
-- Giới hạn độ dài và giá trị phải khớp api/openapi.yaml.

-- +goose Up

CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  -- Giữ nguyên hoa thường đã nhập. Tìm bằng lower(username) để dùng được index.
  username text COLLATE "C" NOT NULL CHECK (username ~ '^[A-Za-z0-9._-]{2,50}$'),
  display_name text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 100 AND display_name = btrim(display_name)),
  password_hash text NOT NULL CHECK (password_hash <> ''),
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX users_username_key ON users (lower(username));

CREATE TABLE roles (
  name text PRIMARY KEY
);

INSERT INTO roles (name) VALUES ('cashier'), ('barista'), ('server'), ('manager');

CREATE TABLE user_roles (
  user_id uuid NOT NULL REFERENCES users,
  role text NOT NULL REFERENCES roles,
  PRIMARY KEY (user_id, role)
);

CREATE TABLE sessions (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  user_id uuid NOT NULL REFERENCES users,
  -- SHA-256 của token. Không lưu token gốc.
  token_hash bytea NOT NULL CONSTRAINT sessions_token_hash_key UNIQUE CHECK (octet_length(token_hash) = 32),
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

-- Các lần nhập sai mật khẩu, dùng để giới hạn số lần thử.
CREATE TABLE login_attempts (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  kind text NOT NULL CHECK (kind IN ('login', 'change_password')),
  -- Tên đã nhập, đổi sang chữ thường. Có thể không thuộc nhân viên nào.
  username text NOT NULL CHECK (char_length(username) BETWEEN 1 AND 100),
  ip inet NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX login_attempts_lookup_idx ON login_attempts (kind, username, ip, created_at);
CREATE INDEX login_attempts_created_at_idx ON login_attempts (created_at);

-- name_key là tên đã chuẩn hóa để so trùng, do server tính. Chỉ so bằng, nên dùng COLLATE "C"
-- để index không phụ thuộc bản glibc.
CREATE TABLE categories (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100 AND name = btrim(name)),
  name_key text COLLATE "C" NOT NULL CONSTRAINT categories_name_key UNIQUE CHECK (name_key <> ''),
  position integer NOT NULL DEFAULT 0 CHECK (position BETWEEN 0 AND 10000),
  active boolean NOT NULL DEFAULT true,
  version bigint NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE products (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  category_id uuid NOT NULL REFERENCES categories,
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100 AND name = btrim(name)),
  name_key text COLLATE "C" NOT NULL CHECK (name_key <> ''),
  description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
  position integer NOT NULL DEFAULT 0 CHECK (position BETWEEN 0 AND 10000),
  active boolean NOT NULL DEFAULT true,
  sold_out boolean NOT NULL DEFAULT false,
  version bigint NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT products_name_key UNIQUE (category_id, name_key)
);

-- PUT sửa từng dòng, nên hai size có thể tạm trùng tên khi đổi tên cho nhau. Trước khi sửa, chạy
--   SET CONSTRAINTS product_variants_name_key DEFERRED
-- và sửa xong thì chạy lại với IMMEDIATE, để lỗi trùng tên hiện ra trước khi commit.
-- Ràng buộc DEFERRABLE không dùng được với ON CONFLICT.
CREATE TABLE product_variants (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  product_id uuid NOT NULL REFERENCES products,
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100 AND name = btrim(name)),
  name_key text COLLATE "C" NOT NULL CHECK (name_key <> ''),
  price bigint NOT NULL CHECK (price BETWEEN 0 AND 100000000),
  position integer NOT NULL DEFAULT 0 CHECK (position BETWEEN 0 AND 10000),
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT product_variants_name_key UNIQUE (product_id, name_key) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE TABLE modifier_groups (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100 AND name = btrim(name)),
  name_key text COLLATE "C" NOT NULL CONSTRAINT modifier_groups_name_key UNIQUE CHECK (name_key <> ''),
  min_select integer NOT NULL CHECK (min_select BETWEEN 0 AND 50),
  max_select integer NOT NULL CHECK (max_select BETWEEN 0 AND 50),
  active boolean NOT NULL DEFAULT true,
  version bigint NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT modifier_groups_select_check CHECK (min_select <= max_select)
);

-- Đổi tên cho nhau như product_variants.
CREATE TABLE modifiers (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  group_id uuid NOT NULL REFERENCES modifier_groups,
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100 AND name = btrim(name)),
  name_key text COLLATE "C" NOT NULL CHECK (name_key <> ''),
  price bigint NOT NULL CHECK (price BETWEEN 0 AND 100000000),
  position integer NOT NULL DEFAULT 0 CHECK (position BETWEEN 0 AND 10000),
  active boolean NOT NULL DEFAULT true,
  sold_out boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT modifiers_name_key UNIQUE (group_id, name_key) DEFERRABLE INITIALLY IMMEDIATE
);

-- position là chỉ số từ 0 trong modifier_group_ids, tối đa 20 nhóm mỗi món.
CREATE TABLE product_modifier_groups (
  product_id uuid NOT NULL REFERENCES products,
  modifier_group_id uuid NOT NULL REFERENCES modifier_groups,
  position integer NOT NULL CHECK (position BETWEEN 0 AND 19),
  PRIMARY KEY (product_id, modifier_group_id),
  CONSTRAINT product_modifier_groups_position_key UNIQUE (product_id, position) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE INDEX product_modifier_groups_modifier_group_id_idx ON product_modifier_groups (modifier_group_id);

CREATE TABLE audit_logs (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  -- NULL khi thao tác chạy bằng lệnh trên server.
  actor_id uuid REFERENCES users,
  action text NOT NULL CHECK (action <> ''),
  entity_type text NOT NULL CHECK (entity_type <> ''),
  entity_id uuid NOT NULL,
  before jsonb,
  after jsonb,
  reason text,
  request_id text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audit_logs_entity_idx ON audit_logs (entity_type, entity_id, created_at);
CREATE INDEX audit_logs_created_at_idx ON audit_logs (created_at);

-- +goose StatementBegin
CREATE FUNCTION audit_logs_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'audit_logs chỉ được ghi thêm, không được %', TG_OP;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER audit_logs_append_only
  BEFORE UPDATE OR DELETE OR TRUNCATE ON audit_logs
  FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_append_only();
