-- Hapus tabel bookings legacy beserta kolom booking_id yang sudah tidak dipakai.
-- Aman dijalankan baik pada DB baru maupun DB yang pernah memakai tabel bookings.
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_booking_id_fkey;
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_booking_id_key;
ALTER TABLE invoices DROP COLUMN IF EXISTS booking_id;

ALTER TABLE transactions DROP CONSTRAINT IF EXISTS transactions_booking_id_fkey;
ALTER TABLE transactions DROP COLUMN IF EXISTS booking_id;

DROP TABLE IF EXISTS bookings;
