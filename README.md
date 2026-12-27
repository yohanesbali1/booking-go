# Antrian Tiket API

REST API antrian tiket dengan **Go**, **Gin**, **GORM**, **PostgreSQL**, dan **Dragonfly** (Redis-compatible).

## Fitur utama
- Auth JWT (register/login) + RBAC permission dari database (`roles`, `permissions`, `role_permissions`).
- Permission check di-cache ke Redis (async refresh saat set role) agar tidak selalu query DB.
- Master admin untuk set role user (`user:manage`).
- Manajemen tiket (admin) dan booking tiket (customer).
- Antrian booking menggunakan Dragonfly/Redis (LPOP atomik untuk `next`, wajib password).
- Request validation (Gin binding + validasi bisnis).
- Response JSON konsisten (envelope `success/message/data/errors`).
- Migration SQL versi (`migrations/`) dan seeder SQL (`seeders/`).

## Struktur proyek
```text
.
├── cmd/api/main.go
├── internal/
│   ├── config/        # load env
│   ├── database/      # koneksi Postgres (GORM) & Redis
│   ├── model/         # model GORM
│   ├── dto/           # request/response resource
│   ├── service/       # business logic + permission check
│   ├── handler/       # HTTP handler (Gin)
│   ├── middleware/    # auth JWT & permission
│   ├── router/        # definisi route
│   └── util/          # JWT helper
├── migrations/        # SQL migration (golang-migrate)
├── seeders/           # SQL seeder (dijalankan via make seeder)
├── Makefile
├── Dockerfile
└── docker-compose.yml
```

## Menjalankan (Docker)
Postgres **tidak** ada di `docker-compose.yml` project ini (dipisah ke compose DB khusus).

1. Jalankan stack Postgres terpisah (pastikan port `5432` ter-expose ke host).
2. Siapkan `.env` (dari `.env.example`). Untuk API yang jalan di Docker, gunakan host `host.docker.internal` dan set password Redis:
   ```env
   DATABASE_URL=postgres://demo:demo@host.docker.internal:5432/antrian?sslmode=disable
   REDIS_PASSWORD=ganti-password-redis-lokal
   ```
3. Jalankan migration & seeder dari host (menggunakan `DATABASE_URL` di `.env`):
   ```bash
   make migrate-up
   make seeder
   ```
4. Jalankan API + Dragonfly:
   ```bash
   docker compose up --build
   ```

> `Dockerfile` tidak menyalin `.env` atau `Dockerfile` ke dalam image (lihat `.dockerignore`).

## Menjalankan lokal
1. Siapkan Postgres (dari compose DB terpisah) & Dragonfly/Redis, copy `.env.example` ke `.env` (untuk lokal gunakan host `localhost`).
2. Jalankan migration & seeder:
   ```bash
   make migrate-up
   make seeder
   ```
3. Jalankan API: `make run`

> `seeders/000001_roles_permissions.sql` wajib dijalankan sebelum register/login karena `users.role` mereferensikan tabel `roles`. Untuk DB yang sudah jalan, jalankan migration `000004_*` agar permission `user:manage` tersedia.

## Perintah Makefile
- `make run` - jalankan API lokal
- `make migrate-create name=xxx` / `make migrate-up` / `make migrate-down`
- `make seeder` - jalankan semua seeder
- `make seeder only=2` / `make seeder range=1-2` / `make seeder from=1 to=3` / `make seeder name=users`

## Seeder
| File | Isi |
|---|---|
| `000001_roles_permissions.sql` | roles (`admin`, `customer`), permissions (`ticket:manage`, `queue:manage`, `ticket:browse`, `booking:own`, `user:manage`, `transaction:read`), mapping role_permissions |
| `000002_users.sql` | user demo admin & customer |
| `000003_master_tickets.sql` | contoh master tiket |

Kredensial demo (lokal):
- Admin: `admin@example.com` / `password`
- Customer: `customer@example.com` / `password`

## Endpoint
| Method | Path | Permission | Role |
|---|---|---|---|
| POST | /api/register | publik | semua |
| POST | /api/login | publik | semua |
| GET | /api/tickets | ticket:browse | customer |
| GET | /api/tickets/:id | ticket:browse | customer |
| POST | /api/tickets/:id/booking-token | booking:own | customer |
| POST | /api/tickets/:id/invoices | booking:own | customer |
| GET | /api/my/queue?status= | booking:own | customer |
| DELETE | /api/invoices/:id/cancel | booking:own | customer |
| GET | /api/invoices | booking:own | customer |
| GET | /api/invoices/:id | booking:own | customer |
| GET | /api/transactions | booking:own | customer |
| GET | /api/me | booking:own | customer |
| PATCH | /api/me | booking:own | customer |
| DELETE | /api/me (soft delete) | booking:own | customer |
| POST | /api/admin/tickets | ticket:manage | admin |
| GET | /api/admin/tickets | ticket:manage | admin |
| GET | /api/admin/tickets/:id | ticket:manage | admin |
| PUT | /api/admin/tickets/:id | ticket:manage | admin |
| PATCH | /api/admin/tickets/:id/status | ticket:manage | admin |
| DELETE | /api/admin/tickets/:id (soft delete) | ticket:manage | admin |
| POST | /api/admin/tickets/:id/next | queue:manage | admin |
| POST | /api/admin/invoices/:id/done | queue:manage | admin |
| GET | /api/admin/users | user:manage | admin |
| POST | /api/admin/users | user:manage | admin |
| GET | /api/admin/users/:id | user:manage | admin |
| PATCH | /api/admin/users/:id | user:manage | admin |
| DELETE | /api/admin/users/:id (soft delete) | user:manage | admin |
| PATCH | /api/admin/users/:id/role | user:manage | admin |
| GET | /api/admin/transactions | transaction:read | admin |

Filter list tiket: `start_date`, `end_date`, `qty` (sisa minimal), `status`.
Tiket "ready": status `active`, sisa > 0, dan hari ini (WIB) berada dalam periode.

## Contoh request
```bash
curl -X POST localhost:8080/api/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","password":"password"}'
```

## Format response
Sukses:
```json
{"success": true, "message": "ok", "data": {}}
```
Error:
```json
{"success": false, "message": "pesan error", "errors": null}
```

## Catatan
- Migration adalah sumber kebenaran skema DB (bukan GORM AutoMigrate).
- Password dibatasi 8-72 karakter/byte (batas bcrypt).
- Dragonfly (Redis-compatible) wajib pakai password (`REDIS_PASSWORD`); docker-compose menjalankan Dragonfly dengan `--requirepass`.
- Permission dicek via DB + cache Dragonfly/Redis (`rbac:perm:{role}`, TTL `RBAC_CACHE_TTL_SECONDS`). Saat admin set role user, cache role di-refresh async (best effort).
- Perubahan role berlaku penuh setelah user login ulang karena JWT lama masih menyimpan role sampai expired.
- Flow booking baru: minta token Dragonfly/Redis sekali pakai via `POST /api/tickets/:id/booking-token`, lalu `POST /api/tickets/:id/invoices` (body/header `booking_token`). Sistem langsung membuat **invoice** dan antrean diproses via Dragonfly.
- Antrian per session tiket: maksimal `QUEUE_MAX_WAITING` invoice `waiting` aktif (default 10). Jika penuh, invoice masuk `waiting_list` dan otomatis dipromosikan saat ada slot (cancel/expire/call next).
- User bisa lihat `/api/invoices`, `/api/my/queue`, `/api/transactions`; admin bisa rekapan semua user lewat `/api/admin/transactions`.
- Invoice yang sudah dipanggil (`called`) punya TTL `QUEUE_CALL_TTL_MINUTES` menit (default 5); jika lewat TTL otomatis jadi `expired`, stok dikembalikan aman (tidak bisa melebihi qty), dan waiting list dipromosikan.
- Anti double-book/minus stok: token di-consume atomik, row tiket di-lock saat booking, update stok pakai guard `remaining > 0` / `LEAST(..., qty)`, transisi status bersyarat + transaksi DB, dan constraint DB (`remaining >=0 <=qty`, unique active invoice per user/ticket).
- Ticketing admin: CRUD penuh (`POST/GET/PUT/PATCH/DELETE`), delete ticket bersifat soft delete.
- User: admin CRUD + role, user bisa `/api/me` (update) dan delete akun bersifat soft delete (login ditolak setelah soft delete).
- Tabel `bookings` sudah dihapus total dari skema dan migrasi (`000007_drop_bookings_legacy`); `invoices` adalah satu-satunya sumber antrean & pembayaran.
- Logging: semua aktivitas (HTTP request, auth, CRUD, invoice/queue, worker, error) ditulis JSON ke file baru per hari `logs/antrian-YYYY-MM-DD.log` (WIB) + stdout. Konfigurasi: `LOG_ENABLED`, `LOG_DIR`, `LOG_PREFIX`, `LOG_TO_STDOUT`, `LOG_TIMEZONE`. Password/JWT tidak pernah dicatat.
- OpenTelemetry: aktifkan `OTEL_ENABLED=true` untuk ekspor **traces + logs** via OTLP gRPC (`OTEL_EXPORTER_OTLP_ENDPOINT`, default `localhost:4317`, `OTEL_EXPORTER_OTLP_INSECURE=true`). `trace_id`/`span_id` ikut tercatat di file log. Collector opsional: `docker compose --profile otel up` dengan `otel-collector-config.yaml`.
- Untuk demo lokal saja; belum ada rate limit, Swagger, dan integration test penuh.
