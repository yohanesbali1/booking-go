# Antrian Tiket API

REST API untuk autentikasi, RBAC, master tiket, antrean virtual, cart, serta invoice yang dibangun dengan Go, Gin, GORM, PostgreSQL, dan Dragonfly/Redis.

## Status fitur

- [x] Autentikasi register dan login JWT
- [x] RBAC role dan permission berbasis database
- [x] Cache permission role dengan Dragonfly/Redis
- [x] Profil user dan soft delete akun
- [x] CRUD role, permission, dan pengaturan role user untuk admin
- [x] CRUD master tiket dan perubahan status tiket
- [x] Filter tiket aktif yang tersedia
- [x] Waiting room global dengan join, status, heartbeat, dan leave
- [x] Queue session token dengan validasi dan lease
- [x] Cart dan reservation item menggunakan Redis
- [x] Checkout cart menjadi invoice
- [x] Daftar dan detail invoice milik user
- [x] Daftar, detail, dan perubahan status invoice oleh admin
- [x] Worker expiry untuk cart
- [x] Migration SQL dan seeder SQL
- [x] Logging JSON harian ke file dan stdout
- [x] OpenTelemetry traces dan logs melalui OTLP gRPC
- [x] Health check API dan Dragonfly
- [x] Response JSON konsisten

## Teknologi

- Go dan Gin
- GORM dan PostgreSQL
- Dragonfly/Redis
- JWT
- golang-migrate
- Docker Compose
- OpenTelemetry OTLP

## Struktur proyek

```text
.
├── cmd/api/main.go
├── internal/
│   ├── config/
│   ├── database/
│   ├── dto/
│   ├── handler/
│   ├── middleware/
│   ├── model/
│   ├── observability/
│   ├── queue/
│   ├── router/
│   ├── service/
│   ├── util/
│   └── worker/
├── migrations/
├── seeders/
├── postman/
├── docker-compose.yml
├── Dockerfile
├── Makefile
└── otel-collector-config.yaml
```

## Persiapan

Salin environment example:

```bash
cp .env.example .env
```

Untuk penggunaan lokal, isi minimal variabel berikut:

```env
APP_PORT=8080
DATABASE_URL=postgres://demo:demo@localhost:5432/antrian?sslmode=disable
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=ganti-password-redis-lokal
JWT_SECRET=ganti-secret-lokal
```

Variabel tambahan beserta default tersedia di `.env.example`.

> PostgreSQL tidak dijalankan oleh `docker-compose.yml` proyek ini. Jalankan PostgreSQL pada port `5432` secara terpisah. Saat API dijalankan sebagai container, `DATABASE_URL` harus menggunakan host yang dapat dijangkau container, misalnya `host.docker.internal`.

## Menjalankan dengan Docker

1. Pastikan PostgreSQL tersedia dari container dan buat database `antrian`.
2. Siapkan `.env` dengan `DATABASE_URL` menuju PostgreSQL host dan password Dragonfly.
3. Jalankan migration dan seeder dari host:

```bash
make migrate-up
make seeder
```

4. Jalankan API dan Dragonfly:

```bash
docker compose up --build
```

Endpoint dasar tersedia di:

- `http://localhost:8080/`
- `http://localhost:8080/health`

## Menjalankan lokal

Pastikan PostgreSQL dan Dragonfly/Redis sudah berjalan, lalu:

```bash
make migrate-up
make seeder
make run
```

Menjalankan `make run` akan membaca variabel `DATABASE_URL` dari `.env` dan menjalankan API pada `APP_PORT`.

## Perintah Makefile

```bash
make run
make db-check
make migrate-create name=nama_migration
make migrate-up
make migrate-down
make migrate-force version=10
make seeder
make seeder only=2
make seeder range=1-2
make seeder from=1 to=3
make seeder name=users
```

## Seeder

| File | Isi |
|---|---|
| `000001_roles_permissions.sql` | Role `admin` dan `customer`, permission, serta pemetaan role-permission |
| `000002_users.sql` | Akun demo admin dan customer |
| `000003_master_tickets.sql` | Data master tiket contoh |

Kredensial demo:

- Admin: `admin@example.com` / `password`
- Customer: `customer@example.com` / `password`

## Endpoint API

Authorization: kirim `Authorization: Bearer <jwt>` untuk endpoint yang dilindungi.

Queue: kirim `X-Queue-Token: <access_token>` pada endpoint cart/ticket yang membutuhkan queue guard.

### Root dan autentikasi

| Method | Path | Akses |
|---|---|---|
| GET | `/` | Publik |
| GET | `/health` | Publik |
| POST | `/api/register` | Publik |
| POST | `/api/login` | Publik |

### User

| Method | Path | Permission |
|---|---|---|
| GET | `/api/me` | `booking:own` |
| PATCH | `/api/me` | `booking:own` |
| DELETE | `/api/me` | `booking:own` |
| GET | `/api/invoices` | `order:own` |
| GET | `/api/invoices/:id` | `order:own` |
| GET | `/api/my/invoices` | `order:own` |
| GET | `/api/my/invoices/:id` | `order:own` |

### Waiting room dan antrean

| Method | Path | Permission |
|---|---|---|
| POST | `/api/queue/join` | `queue:access` |
| GET | `/api/queue/status` | `queue:access` |
| POST | `/api/queue/heartbeat` | `queue:access` |
| POST | `/api/queue/leave` | `queue:access` |
| POST | `/api/queue/validate` | `queue:access` + queue guard |
| DELETE | `/api/queue/token` | `queue:access` |

### Cart dan tiket customer

| Method | Path | Permission |
|---|---|---|
| GET | `/api/tickets` | `ticket:browse` |
| GET | `/api/tickets/:id` | `ticket:browse` |
| POST | `/api/cart/items` | `cart:own` |
| GET | `/api/cart` | `cart:own` |
| DELETE | `/api/cart/items/:ticket_id` | `cart:own` |
| DELETE | `/api/cart` | `cart:own` |
| POST | `/api/order` | `order:own` |

### Admin tiket

| Method | Path | Permission |
|---|---|---|
| POST | `/api/admin/tickets` | `ticket:manage` |
| GET | `/api/admin/tickets` | `ticket:manage` |
| GET | `/api/admin/tickets/:id` | `ticket:manage` |
| PUT | `/api/admin/tickets/:id` | `ticket:manage` |
| PATCH | `/api/admin/tickets/:id/status` | `ticket:manage` |
| DELETE | `/api/admin/tickets/:id` | `ticket:manage` |

### Admin user dan RBAC

| Method | Path | Permission |
|---|---|---|
| GET | `/api/admin/users` | `user:manage` |
| POST | `/api/admin/users` | `user:manage` |
| GET | `/api/admin/users/:id` | `user:manage` |
| PATCH | `/api/admin/users/:id` | `user:manage` |
| DELETE | `/api/admin/users/:id` | `user:manage` |
| PATCH | `/api/admin/users/:id/role` | `user:manage` |
| GET | `/api/admin/roles` | `role:manage` |
| POST | `/api/admin/roles` | `role:manage` |
| DELETE | `/api/admin/roles/:name` | `role:manage` |
| GET | `/api/admin/roles/:name/permissions` | `role:manage` |
| POST | `/api/admin/role-permissions` | `role:manage` |
| DELETE | `/api/admin/role-permissions` | `role:manage` |
| GET | `/api/admin/permissions` | `permission:manage` |
| POST | `/api/admin/permissions` | `permission:manage` |
| DELETE | `/api/admin/permissions/:code` | `permission:manage` |

### Admin invoice

| Method | Path | Permission |
|---|---|---|
| GET | `/api/admin/invoices` | `invoice:manage` |
| GET | `/api/admin/invoices/:id` | `invoice:manage` |
| PATCH | `/api/admin/invoices/:id/status` | `invoice:manage` |

## Filter tiket

`GET /api/tickets` mendukung:

- `start_date`
- `end_date`
- `qty`
- `status`

Tiket hanya masuk daftar ready jika status aktif, memiliki stock tersisa, dan tanggal saat ini berada dalam periode tiket menggunakan timezone WIB.

## Contoh request

```bash
curl -X POST http://localhost:8080/api/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","password":"password"}'
```

## Format response

Sukses:

```json
{"success":true,"message":"ok","data":{}}
```

Error:

```json
{"success":false,"message":"pesan error","errors":null}
```

## Konfigurasi penting

| Variabel | Default | Fungsi |
|---|---:|---|
| `APP_PORT` | `8080` | Port API |
| `DATABASE_URL` | wajib | Koneksi PostgreSQL |
| `REDIS_ADDR` | wajib | Address Dragonfly/Redis |
| `REDIS_PASSWORD` | wajib | Password Dragonfly/Redis |
| `JWT_SECRET` | wajib | Secret signing JWT |
| `QUEUE_MAX_ACTIVE` | `100` | Batas global user aktif dalam waiting room |
| `QUEUE_LEASE_SECONDS` | `60` | Masa lease queue session |
| `QUEUE_ESTIMATE_SECONDS_PER_USER` | `300` | Estimasi waktu tunggu per user |
| `CART_TTL_MINUTES` | `10` | Masa reservation cart |
| `WORKER_INTERVAL_SECONDS` | `2` | Interval worker antrean |
| `CART_EXPIRY_INTERVAL_SECONDS` | `5` | Interval pembatalan cart expired |
| `RBAC_CACHE_TTL_SECONDS` | `300` | TTL cache permission role |
| `LOG_ENABLED` | `true` | Aktifkan logging file |
| `LOG_DIR` | `./logs` | Direktori log |
| `LOG_TO_STDOUT` | `true` | Kirim log ke stdout |
| `LOG_TIMEZONE` | `Asia/Jakarta` | Nama file dan tanggal log |
| `OTEL_ENABLED` | `false` | Aktifkan OpenTelemetry |

## Catatan operasional

- Migration adalah sumber kebenaran skema database.
- Jalankan seeder `000001_roles_permissions.sql` sebelum register/login.
- Password dibatasi 8 sampai 72 byte karena batas bcrypt.
- Soft delete digunakan untuk user dan tiket.
- Cart reservasi mengurangi atau mengontrol stok melalui worker dan operasi antrean Redis.
- Perubahan role dapat memerlukan login ulang karena JWT menyimpan role.
- Log ditulis ke `logs/antrian-YYYY-MM-DD.log` dan mendukung OTLP logs/traces bila `OTEL_ENABLED=true`.
- Koleksi Postman tersedia pada direktori `postman/`.
- Untuk collector OpenTelemetry: `docker compose --profile otel up`.
