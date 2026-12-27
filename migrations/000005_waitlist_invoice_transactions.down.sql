DELETE FROM role_permissions WHERE role_name = 'admin' AND permission_code = 'transaction:read';
DELETE FROM permissions WHERE code = 'transaction:read';

DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS invoices;

ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_price_check;
ALTER TABLE tickets DROP COLUMN IF EXISTS price;
