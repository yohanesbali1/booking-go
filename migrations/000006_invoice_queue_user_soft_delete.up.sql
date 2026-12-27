-- users: soft delete + timestamps
ALTER TABLE users ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE users ADD COLUMN IF NOT EXISTS name TEXT NOT NULL DEFAULT '';

-- replace unique email with partial unique for active users
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    WHERE t.relname = 'users' AND c.conname = 'users_email_key'
  ) THEN
    ALTER TABLE users DROP CONSTRAINT users_email_key;
  END IF;
END $$;
CREATE UNIQUE INDEX IF NOT EXISTS users_email_active_unique ON users(email) WHERE deleted_at IS NULL;

-- tickets: soft delete + timestamps
ALTER TABLE tickets ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL;
ALTER TABLE tickets ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

-- invoices: ensure queue lifecycle columns/constraints (no bookings table involved)
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS called_at TIMESTAMPTZ NULL;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS promoted_at TIMESTAMPTZ NULL;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS booking_token_jti TEXT NULL;

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_status_check;
ALTER TABLE invoices ADD CONSTRAINT invoices_status_check
  CHECK (status IN ('issued','waiting','waiting_list','called','done','cancelled','expired','paid','refunded'));

CREATE UNIQUE INDEX IF NOT EXISTS one_active_invoice_per_user_ticket
  ON invoices(user_id, ticket_id)
  WHERE status IN ('waiting','waiting_list','called');

CREATE INDEX IF NOT EXISTS idx_invoices_ticket_status_id ON invoices(ticket_id, status, id);
CREATE INDEX IF NOT EXISTS idx_invoices_called_expiry ON invoices(status, called_at) WHERE status = 'called';
CREATE INDEX IF NOT EXISTS idx_invoices_user_status ON invoices(user_id, status, issued_at DESC);

-- ensure stock bounds
UPDATE tickets SET remaining = 0 WHERE remaining < 0;
UPDATE tickets SET remaining = qty WHERE remaining > qty;
