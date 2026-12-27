-- tickets: add price for invoice snapshot
ALTER TABLE tickets
  ADD COLUMN IF NOT EXISTS price BIGINT NOT NULL DEFAULT 0;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'tickets_price_check'
  ) THEN
    ALTER TABLE tickets ADD CONSTRAINT tickets_price_check CHECK (price >= 0);
  END IF;
END $$;

-- safety: normalize any drifted remaining values
UPDATE tickets SET remaining = 0 WHERE remaining < 0;
UPDATE tickets SET remaining = qty WHERE remaining > qty;

-- invoices are the single source of truth for queue + payment
CREATE TABLE IF NOT EXISTS invoices (
  id BIGSERIAL PRIMARY KEY,
  invoice_no TEXT NOT NULL UNIQUE,
  user_id BIGINT NOT NULL REFERENCES users(id),
  ticket_id BIGINT NOT NULL REFERENCES tickets(id),
  amount BIGINT NOT NULL DEFAULT 0 CHECK (amount >= 0),
  status TEXT NOT NULL DEFAULT 'issued'
    CHECK (status IN ('issued','waiting','waiting_list','called','done','cancelled','expired','paid','refunded')),
  called_at TIMESTAMPTZ NULL,
  promoted_at TIMESTAMPTZ NULL,
  booking_token_jti TEXT NULL,
  issued_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS one_active_invoice_per_user_ticket
  ON invoices(user_id, ticket_id)
  WHERE status IN ('waiting','waiting_list','called');
CREATE INDEX IF NOT EXISTS idx_invoices_user_issued_at ON invoices(user_id, issued_at DESC);
CREATE INDEX IF NOT EXISTS idx_invoices_issued_at ON invoices(issued_at DESC);
CREATE INDEX IF NOT EXISTS idx_invoices_ticket_status_id ON invoices(ticket_id, status, id);
CREATE INDEX IF NOT EXISTS idx_invoices_called_expiry ON invoices(status, called_at) WHERE status = 'called';
CREATE INDEX IF NOT EXISTS idx_invoices_user_status ON invoices(user_id, status, issued_at DESC);

-- transaction history (append-only)
CREATE TABLE IF NOT EXISTS transactions (
  id BIGSERIAL PRIMARY KEY,
  invoice_id BIGINT NULL REFERENCES invoices(id),
  user_id BIGINT NOT NULL REFERENCES users(id),
  ticket_id BIGINT NULL REFERENCES tickets(id),
  type TEXT NOT NULL,
  status TEXT NOT NULL,
  amount BIGINT NOT NULL DEFAULT 0,
  note TEXT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_transactions_user_created_at ON transactions(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_created_at ON transactions(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_ticket_created_at ON transactions(ticket_id, created_at DESC);

-- RBAC permission for admin recap
INSERT INTO roles (name) VALUES
  ('admin'),
  ('customer')
ON CONFLICT (name) DO NOTHING;

INSERT INTO permissions (code) VALUES
  ('transaction:read')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_name, permission_code) VALUES
  ('admin', 'transaction:read')
ON CONFLICT (role_name, permission_code) DO NOTHING;
