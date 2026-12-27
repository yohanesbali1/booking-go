INSERT INTO roles (name) VALUES
  ('admin'),
  ('customer')
ON CONFLICT (name) DO NOTHING;

INSERT INTO permissions (code) VALUES
  ('ticket:manage'),
  ('queue:manage'),
  ('ticket:browse'),
  ('booking:own'),
  ('user:manage'),
  ('transaction:read'),
  ('queue:access'),
  ('cart:own'),
  ('order:own'),
  ('invoice:manage'),
  ('role:manage'),
  ('permission:manage')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_name, permission_code) VALUES
  ('admin', 'ticket:manage'),
  ('admin', 'queue:manage'),
  ('admin', 'user:manage'),
  ('admin', 'transaction:read'),
  ('admin', 'invoice:manage'),
  ('admin', 'role:manage'),
  ('admin', 'permission:manage'),
  ('customer', 'ticket:browse'),
  ('customer', 'booking:own'),
  ('customer', 'queue:access'),
  ('customer', 'cart:own'),
  ('customer', 'order:own')
ON CONFLICT (role_name, permission_code) DO NOTHING;
