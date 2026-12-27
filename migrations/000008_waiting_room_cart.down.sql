DELETE FROM role_permissions WHERE permission_code IN
  ('queue:access','cart:own','order:own','invoice:manage','role:manage','permission:manage');
DELETE FROM permissions WHERE code IN
  ('queue:access','cart:own','order:own','invoice:manage','role:manage','permission:manage');

ALTER TABLE invoices DROP COLUMN IF EXISTS source;
DROP TABLE IF EXISTS invoice_items;
DROP TABLE IF EXISTS cart_items;
DROP TABLE IF EXISTS carts;
