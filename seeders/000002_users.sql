-- Enable PostgreSQL pgcrypto extension
CREATE EXTENSION IF NOT EXISTS pgcrypto;

INSERT INTO users (
    email,
    password_hash,
    role
) VALUES
(
    'admin@example.com',
    crypt('password', gen_salt('bf', 10)),
    'admin'
),
(
    'customer@example.com',
    crypt('password', gen_salt('bf', 10)),
    'customer'
)
ON CONFLICT (email) WHERE deleted_at IS NULL DO NOTHING;