DELETE FROM role_permissions
WHERE role_name = 'admin' AND permission_code = 'user:manage';

DELETE FROM permissions
WHERE code = 'user:manage';
