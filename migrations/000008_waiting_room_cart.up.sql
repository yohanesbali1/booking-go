-- Waiting room global + cart/order flow
CREATE TABLE IF NOT EXISTS carts (
  id BIGSERIAL PRIMARY KEY,
  session_id TEXT NOT NULL,
  user_id BIGINT NOT NULL REFERENCES users(id),
  status TEXT NOT NULL DEFAULT 'open'
    CHECK (status IN ('open','converted','expired','cancelled')),
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS carts_open_session_unique ON carts(session_id) WHERE status = 'open';
CREATE INDEX IF NOT EXISTS idx_carts_user_status ON carts(user_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_carts_status_expiry ON carts(status, expires_at);

CREATE TABLE IF NOT EXISTS cart_items (
  id BIGSERIAL PRIMARY KEY,
  cart_id BIGINT NOT NULL REFERENCES carts(id) ON DELETE CASCADE,
  user_id BIGINT NOT NULL REFERENCES users(id),
  ticket_id BIGINT NOT NULL REFERENCES tickets(id),
  qty INT NOT NULL CHECK (qty > 0),
  unit_price BIGINT NOT NULL DEFAULT 0 CHECK (unit_price >= 0),
  status TEXT NOT NULL DEFAULT 'reserved'
    CHECK (status IN ('reserved','converted','expired','cancelled')),
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (cart_id, ticket_id)
);
CREATE INDEX IF NOT EXISTS idx_cart_items_status_expiry ON cart_items(status, expires_at);
CREATE INDEX IF NOT EXISTS idx_cart_items_ticket_status ON cart_items(ticket_id, status);
CREATE INDEX IF NOT EXISTS idx_cart_items_user_status ON cart_items(user_id, status);

CREATE TABLE IF NOT EXISTS invoice_items (
  id BIGSERIAL PRIMARY KEY,
  invoice_id BIGINT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
  ticket_id BIGINT NOT NULL REFERENCES tickets(id),
  ticket_name TEXT NOT NULL,
  qty INT NOT NULL CHECK (qty > 0),
  unit_price BIGINT NOT NULL DEFAULT 0 CHECK (unit_price >= 0),
  subtotal BIGINT NOT NULL DEFAULT 0 CHECK (subtotal >= 0)
);
CREATE INDEX IF NOT EXISTS idx_invoice_items_invoice ON invoice_items(invoice_id);

ALTER TABLE invoices ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'legacy';

-- Permissions baru untuk waiting room, cart/order, invoice & role/permission CRUD
INSERT INTO permissions (code) VALUES
  ('queue:access'),
  ('cart:own'),
  ('order:own'),
  ('invoice:manage'),
  ('role:manage'),
  ('permission:manage')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_name, permission_code) VALUES
  ('customer', 'queue:access'),
  ('customer', 'cart:own'),
  ('customer', 'order:own'),
  ('admin', 'invoice:manage'),
  ('admin', 'role:manage'),
  ('admin', 'permission:manage')
ON CONFLICT (role_name, permission_code) DO NOTHING;
