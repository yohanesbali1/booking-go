INSERT INTO roles (name) VALUES
  ('admin'),
  ('customer')
ON CONFLICT (name) DO NOTHING;

INSERT INTO permissions (code) VALUES
  ('user:manage')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_name, permission_code) VALUES
  ('admin', 'user:manage')
ON CONFLICT (role_name, permission_code) DO NOTHING;
