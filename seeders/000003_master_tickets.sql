-- Master tiket contoh (idempotent berdasarkan name + start_date)
INSERT INTO tickets (name, qty, remaining, price, start_date, end_date, status)
SELECT v.name, v.qty, v.qty, v.price, v.start_date, v.end_date, v.status
FROM (VALUES
  ('Konser Utama',   100, 50000::bigint, DATE '2026-01-01', DATE '2027-12-31', 'active'),
  ('Pameran Seni',    50, 25000::bigint, DATE '2026-01-01', DATE '2027-12-31', 'active'),
  ('Workshop Musik',  30, 15000::bigint, DATE '2026-01-01', DATE '2027-12-31', 'draft')
) AS v(name, qty, price, start_date, end_date, status)
WHERE NOT EXISTS (
  SELECT 1 FROM tickets t
  WHERE t.name = v.name AND t.start_date = v.start_date
);
