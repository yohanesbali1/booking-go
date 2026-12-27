DROP INDEX IF EXISTS idx_invoices_user_status;
DROP INDEX IF EXISTS idx_invoices_called_expiry;
DROP INDEX IF EXISTS idx_invoices_ticket_status_id;
DROP INDEX IF EXISTS one_active_invoice_per_user_ticket;

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_status_check;
ALTER TABLE invoices ADD CONSTRAINT invoices_status_check
  CHECK (status IN ('issued','paid','cancelled','expired','refunded'));

ALTER TABLE invoices DROP COLUMN IF EXISTS called_at;
ALTER TABLE invoices DROP COLUMN IF EXISTS promoted_at;
ALTER TABLE invoices DROP COLUMN IF EXISTS updated_at;
ALTER TABLE invoices DROP COLUMN IF EXISTS booking_token_jti;

ALTER TABLE tickets DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE tickets DROP COLUMN IF EXISTS updated_at;

DROP INDEX IF EXISTS users_email_active_unique;
ALTER TABLE users ADD CONSTRAINT users_email_key UNIQUE (email);
ALTER TABLE users DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE users DROP COLUMN IF EXISTS updated_at;
ALTER TABLE users DROP COLUMN IF EXISTS name;
