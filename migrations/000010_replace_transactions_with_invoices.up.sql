-- Transaction history is replaced by invoices and invoice_items.
DROP TABLE IF EXISTS transactions;

DELETE FROM role_permissions
WHERE role_name = 'admin' AND permission_code = 'transaction:read';
DELETE FROM permissions
WHERE code = 'transaction:read';
