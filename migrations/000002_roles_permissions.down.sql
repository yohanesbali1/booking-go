ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_fk;
ALTER TABLE users ADD CONSTRAINT users_role_check
  CHECK (role IN ('admin','customer'));

DROP TABLE IF EXISTS role_permissions;
DROP TABLE IF EXISTS permissions;
DROP TABLE IF EXISTS roles;
