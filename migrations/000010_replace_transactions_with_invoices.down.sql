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

INSERT INTO permissions (code) VALUES ('transaction:read')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_name, permission_code) VALUES ('admin', 'transaction:read')
ON CONFLICT (role_name, permission_code) DO NOTHING;
