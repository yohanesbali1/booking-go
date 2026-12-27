# Rencana Refactor & Pengembangan Antrian Tiket API

Dokumen ini adalah sumber rencana kerja untuk menyelaraskan kode dengan arsitektur target:

- Framework HTTP: **Gin**, ORM: **GORM** (`gorm.io/driver/postgres`)
- Database: **PostgreSQL** (sumber kebenaran data & stok), **Dragonfly** (Redis-compatible, state antrean & cart)
- **Dua token**: JWT auth token + Redis/queue token opaque
- **Global waiting room** (maksimal 100 user aktif, FIFO, heartbeat + lease 60 detik)
- **Cart ber-TTL 10 menit** dengan reservasi stok → `POST /order` → `invoice`
- **Lua script atomic** untuk semua transisi state penting di Dragonfly
- CRUD user, role & permission, tiket, invoice, dan list tiket customer

> Status: **Fase 1 (refactor Gin/GORM/RBAC/invoice) selesai**. Dokumen ini memuat kondisi aktual + **Fase 2 (waiting room global & cart/order)** yang menjadi target implementasi berikutnya. Checklist Fase 2 ada di Bagian 12.

---

## 1. Kondisi Saat Ini (Aktual)

| Aspek | Implementasi saat ini |
|---|---|
| HTTP | Gin (`internal/router`, `internal/handler`, `internal/middleware`) |
| DB | PostgreSQL + GORM; skema dikelola migration SQL berversi (`migrations/000001`–`000007`), **bukan** AutoMigrate |
| Cache/Queue | Dragonfly via `go-redis/v9` (`REDIS_PASSWORD` wajib, `--requirepass`) |
| Auth | JWT HS256 (`internal/util/jwt.go`), register/login, bcrypt 8–72 byte |
| RBAC | `roles`, `permissions`, `role_permissions` di DB; cache `rbac:perm:{role}` di Dragonfly (`RBAC_CACHE_TTL_SECONDS`) |
| User | Admin CRUD + set role (`user:manage`), self profile `/api/me`, soft delete |
| Tiket | Admin CRUD + status + soft delete; customer list ready + detail (`ticket:browse`) |
| Invoice | `invoices` + `transactions` (append-only); antrean **per-ticket** (`queue:{ticket_id}` list via `RPUSH`/`LPOP`), `waiting`/`waiting_list`/`called`/`done`/`expired`/`cancelled` |
| Admission | `booking:token:{token}` sekali pakai (Lua), `BookingService.Book` langsung membuat invoice |
| Observability | Log JSON harian + stdout (`internal/observability`), OpenTelemetry OTLP opsional |
| Test | Unit test middleware & observability; belum ada integration test penuh |

**Yang akan diubah di Fase 2:**
- Antrean per-ticket (`queue:{ticket_id}`, `/api/tickets/:id/booking-token`, `/api/tickets/:id/invoices`, `/api/admin/tickets/:id/next`, `/api/admin/invoices/:id/done`) digantikan **waiting room global** + **cart/order**.
- Flow booking langsung → invoice digantikan `POST /cart/items` (reservasi 10 menit) → `POST /order` → invoice + `invoice_items`.
- Satu token JWT saja → **JWT + X-Queue-Token** untuk endpoint customer.
- Operasi queue yang sebelumnya masih kompensasi DB/Redis (`RPUSH` setelah commit, `LRem` setelah commit) digantikan **Lua script atomic**.

---

## 2. Struktur Proyek Target

```text
cmd/api/main.go                  # bootstrap: config, DB, Dragonfly, workers, router, shutdown
internal/
├── config/                      # load env
├── database/                    # postgres.go (GORM), redis.go (go-redis/Dragonfly)
├── model/                       # GORM model: user, ticket, invoice, transaction, cart, cart_item, invoice_item
├── dto/                         # request + resource + envelope success/message/data/errors
├── service/                     # auth, user, role, permission, ticket, transaction, order
├── queue/                       # BARU: keys.go, scripts.go (Lua), waiting_room.go, cart.go
├── worker/                      # BARU: promoter.go, cart_expiry.go
├── handler/                     # auth, user, ticket, transaction, queue, cart, order
├── middleware/                  # auth.go (JWT), queue_token.go (BARU), permission.go, request_log.go
├── router/                      # definisi route + dependency wiring
├── observability/               # logger harian + OTel
└── util/                        # jwt.go, token acak
migrations/                      # 000001..000008 (up/down)
seeders/                         # roles/permissions, users, master tickets
Makefile, Dockerfile, docker-compose.yml, .env.example, README.md
```

### Tanggung jawab layer
- **router**: grup route + middleware, tanpa logika bisnis.
- **middleware**: `Auth` memverifikasi JWT; `QueueToken` memverifikasi token Dragonfly & kecocokan `user_id`; `RequirePermission` mengecek RBAC via `PermissionService`.
- **handler**: bind/validasi request → service → envelope response.
- **queue**: satu-satunya tempat akses state `vq:*` di Dragonfly, semua transisi kritis lewat `redis.NewScript` (Lua).
- **worker**: promoter slot aktif & expiry cart; tidak menyimpan state queue di RAM aplikasi.
- **service**: aturan bisnis, transaksi Postgres (stok, cart, invoice), orkestrasi DB + Lua + kompensasi.

---

## 3. Keputusan Desain (Disetujui)

1. **Antrean**: global waiting room, maksimal `QUEUE_MAX_ACTIVE=100` sesi aktif; user ke-101 dst masuk FIFO `vq:waiting`.
2. **Cart**: multi-item (`ticket_id` + `qty`), stok **di-reserve saat masuk cart** dan dikembalikan saat cart expired/dibatalkan; `POST /order` mengkonversi cart menjadi invoice + `invoice_items`.
3. **"Redis reset" saat cart expired**: hanya menghapus **state Dragonfly milik user tersebut** (cart, session, token, slot aktif), mengembalikan stok, lalu mempromosikan user antrean berikutnya. **Bukan** `FLUSHALL`.
4. **Dua token**: `Authorization: Bearer <jwt>` + `X-Queue-Token: <q_...|acc_...>`; `GET /api/queue/status?token=...` tetap menerima query param sesuai spesifikasi.
5. **1 sesi aktif per `user_id`**: `/join` membersihkan sesi lama (termasuk cart & reservasinya) lalu masuk di belakang; frontend menyimpan `access_token` agar refresh saat `allowed` cukup panggil `/status`/heartbeat (tidak kehilangan slot).

---

## 4. Dua Token & Middleware

| Token | Bentuk | Penerbit | Transport | Masa berlaku |
|---|---|---|---|---|
| Auth token | JWT HS256 (`sub=user_id`, `role`) | `POST /api/login` | `Authorization: Bearer` | 1 jam (`util.GenerateToken`) |
| Queue token (waiting) | `q_` + 48 hex acak | `/api/queue/join`, `/api/queue/status` | `X-Queue-Token` / `?token=` | sampai dipromosikan / leave |
| Access token (allowed) | `acc_` + 48 hex acak | `/api/queue/join`, `/api/queue/status`, `promote.lua` | `X-Queue-Token` / `?token=` | lease `QUEUE_LEASE_SECONDS=60`, diperpanjang heartbeat |

`middleware.QueueToken(rdb)`:
1. Ambil token dari header `X-Queue-Token` (fallback query `token` hanya untuk `/api/queue/status`).
2. Lua read-only cek `vq:data:{token}` → `status='allowed'`, `expires_at > now`, `session_id` ada di `vq:active` dengan score `> now`, dan `user_id == middleware.UserID(c)`.
3. Simpan `session_id` & `access_token` ke gin context. Gagal → `401`/`403` (meski JWT valid).

Dipasang pada semua endpoint customer: `/api/tickets`, `/api/cart/*`, `/api/order`, `/api/my/*`, `/api/queue/validate`. Admin & auth tetap cukup JWT + permission.

---

## 5. State Dragonfly & Lua Scripts

### Key
```text
vq:active                  ZSET session_id -> lease_expiry_ms        (maks 100)
vq:waiting                 ZSET session_id -> fifo_sequence
vq:sequence                STRING counter (INCR)
vq:session:{sessionID}     HASH user_id,status,queue_token,access_token,cart_id,created_at,expires_at,sequence
vq:data:{token}            HASH status,session_id,user_id,created_at,expires_at,sequence
vq:user:{userID}           STRING session_id aktif user
vq:cart:{sessionID}        HASH cart_id,user_id,status,expires_at,updated_at
vq:cart:{sessionID}:items  HASH ticket_id -> qty
vq:cart:expiry             ZSET session_id -> cart_expiry_ms
rbac:perm:{role}           JSON array permission (existing)
```

Kenapa sorted set: FIFO `ZRANGE`/`ZPOPMIN`, posisi `ZRANK`, expiry lease & cart `ZRANGEBYSCORE` dengan score timestamp.

### Lua (`internal/queue/scripts.go`, `redis.NewScript`)
Semua `nowMs` dikirim dari Go (tidak bergantung `TIME` di dalam Lua).

| Script | KEYS / ARGV | Tugas atomik |
|---|---|---|
| `join.lua` | `active, waiting, sequence, user:{uid}, session:{sid}, data:{qtok}, data:{atok}`, `sid, qtok, atok, uid, nowMs, leaseMs, maxActive, oldSid...` | Bersihkan sesi lama user, buang active expired, tentukan `allowed`/`waiting`, tulis session + data token + mapping user, kembalikan status/token/posisi |
| `heartbeat.lua` | `data:{atok}, active, session:{sid}`, `sid, uid, nowMs, leaseMs` | Validasi token + session/user, perpanjang score `vq:active` & `expires_at`, kembalikan `expires_in` |
| `status.lua` | `data:{token}, active, waiting, session:{sid}`, `token, uid, nowMs` | Hitung status, `position`, `estimated_wait_seconds`/`estimated_wait`, atau `expires_in` |
| `leave.lua` | semua key sesi + cart + user mapping | Hapus sesi, token, active/waiting, cart & expiry; kembalikan apakah slot aktif dibebaskan |
| `promote.lua` | `waiting, active, session:{nextSid}, data:{newAtok}, data:{oldQtok}, user:{nextUid}`, `nowMs, leaseMs, maxActive, newAtok` | Jika `ZCARD active < maxActive`: `ZPOPMIN waiting`, promosi ke `allowed`, generate `access_token` baru (dari Go), hapus `queue_token` lama |
| `cart_commit.lua` | `data:{atok}, active, session:{sid}, cart:{sid}, cart:{sid}:items, cart:expiry`, `sid, uid, ticketID, qty, nowMs, cartTTLMs` | Validasi allowed + cart aktif + belum expired; init cart TTL 10 menit; tulis item |
| `cart_expire.lua` | `session:{sid}, data:{atok}, active, cart:expiry, cart:{sid}, cart:{sid}:items, user:{uid}`, `sid, uid, nowMs` | Tandai session `expired` (idempoten) sebelum Go restore stok & hapus key |

Catatan Dragonfly: `EVAL`/`EVALSHA`, `ZRANK`, `ZRANGEBYSCORE`, `ZPOPMIN`, `ZADD`, `HSET` didukung penuh oleh `go-redis/v9`.

---

## 6. Alur End-to-End

### A. Waiting Room
1. `POST /api/queue/join` (JWT) → `session_id` unik; tetap `allowed` jika `ZCARD vq:active < 100` (dapat `access_token`, `expires_in: 60`), jika tidak `waiting` (dapat `queue_token`, `position`, `estimated_wait_seconds`, `estimated_wait`).
2. Frontend polling `GET /api/queue/status?token=...`; saat `allowed`, kirim `POST /api/queue/heartbeat` tiap 10–15 detik.
3. Worker promoter (`WORKER_INTERVAL_SECONDS=2`) membersihkan `vq:active` ber-score `<= nowMs` lalu memanggil `promote.lua` → user `waiting[0]` memperoleh `access_token`.
4. `POST /api/queue/leave` / heartbeat berhenti → lease habis → slot dibebaskan → antrean berikutnya dipromosikan.
5. `/join` setelah leave (atau refresh yang memanggil `/join`) membuat `session_id` baru di posisi belakang.

Estimasi waktu: `position * QUEUE_ESTIMATE_SECONDS_PER_USER` (default 300 detik = "5 minutes"); untuk produksi dapat diganti throughput aktual (`rata-rata durasi sesi aktif / maxActive`).

### B. Cart → Order → Invoice
1. `POST /api/cart/items` `{"ticket_id":1,"qty":2}` (JWT + `X-Queue-Token`):
   - `cart_commit.lua` validasi akses & cart (TTL **10 menit fixed** sejak cart dibuat).
   - Transaksi Postgres: `SELECT ... FOR UPDATE` pada tiket, cek `status='active'`, `remaining >= qty`, periode WIB; `UPDATE tickets SET remaining = remaining - qty WHERE ... AND remaining >= qty`; upsert `cart_items` (`status='reserved'`, `expires_at`); catat `transactions.CART_ITEM_RESERVED`.
   - Update hash cart di Dragonfly. Jika Lua gagal pasca-commit DB → kompensasi restore stok & tandai item `cancelled`.
2. `GET /api/cart`: tampilkan item, subtotal, `expires_at`, `expires_in`.
3. `DELETE /api/cart/items/:ticket_id` atau `DELETE /api/cart`: restore stok (`LEAST(remaining+qty, qty)`), hapus item/key cart.
4. `POST /api/order` (JWT + `X-Queue-Token`):
   - Transaksi Postgres: lock `cart_items`, buat `invoices` (`status='issued'`, `amount` = subtotal) + `invoice_items` (snapshot nama/harga/qty), ubah `cart_items.status='converted'`, catat `transactions.ORDER_CREATED`.
   - Hapus key cart di Dragonfly; **slot active tetap berlaku** selama heartbeat aktif (user bisa cart/order lagi atau `/leave`).
   - Admin mengubah status invoice (`paid`/`done`/`cancelled`/`refunded`) lewat `/api/admin/invoices/:id/status`.

### C. Cart Expired 10 Menit (Reset State User + Promosi)
Worker `CART_EXPIRY_INTERVAL_SECONDS=5`:
1. `ZRANGEBYSCORE vq:cart:expiry 0 nowMs` → untuk tiap `sessionID` jalankan `cart_expire.lua` (idempoten antar instance).
2. Transaksi Postgres: `cart_items.status='reserved' → 'expired'`, kembalikan stok tiap tiket `LEAST(remaining+qty, qty)`, catat `transactions.CART_EXPIRED`.
3. Hapus key Dragonfly milik user itu: `vq:cart:{sid}`, `vq:cart:{sid}:items`, `vq:cart:expiry`, `vq:session:{sid}`, `vq:data:{token}`, `vq:user:{uid}`, `ZREM vq:active sid`.
4. Panggil `promote.lua` → `vq:waiting[0]` naik menjadi `allowed`.
User lain tidak terpengaruh.

---

## 7. Perubahan Skema DB (`migrations/000008_*`)

```sql
CREATE TABLE carts (
  id BIGSERIAL PRIMARY KEY,
  session_id TEXT NOT NULL UNIQUE,
  user_id BIGINT NOT NULL REFERENCES users(id),
  status TEXT NOT NULL DEFAULT 'open'
    CHECK (status IN ('open','converted','expired','cancelled')),
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE cart_items (
  id BIGSERIAL PRIMARY KEY,
  cart_id BIGINT NOT NULL REFERENCES carts(id),
  user_id BIGINT NOT NULL REFERENCES users(id),
  ticket_id BIGINT NOT NULL REFERENCES tickets(id),
  qty INT NOT NULL CHECK (qty > 0),
  unit_price BIGINT NOT NULL DEFAULT 0 CHECK (unit_price >= 0),
  status TEXT NOT NULL DEFAULT 'reserved'
    CHECK (status IN ('reserved','converted','expired','cancelled')),
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_cart_items_status_expiry ON cart_items(status, expires_at);
CREATE INDEX idx_cart_items_cart ON cart_items(cart_id);

CREATE TABLE invoice_items (
  id BIGSERIAL PRIMARY KEY,
  invoice_id BIGINT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
  ticket_id BIGINT NOT NULL REFERENCES tickets(id),
  ticket_name TEXT NOT NULL,
  qty INT NOT NULL CHECK (qty > 0),
  unit_price BIGINT NOT NULL DEFAULT 0 CHECK (unit_price >= 0),
  subtotal BIGINT NOT NULL DEFAULT 0 CHECK (subtotal >= 0)
);
CREATE INDEX idx_invoice_items_invoice ON invoice_items(invoice_id);
```

Perubahan lain:
- `invoices`: tambah `source TEXT NOT NULL DEFAULT 'cart_order'` (opsional, untuk audit).
- Permission baru (idempoten): `queue:access`, `cart:own`, `order:own`, `invoice:manage`, `role:manage`, `permission:manage`; mapping customer/admin di migration + `seeders/000001_roles_permissions.sql`.
- `internal/service/ticket_service.go` (`Update`): saat menghitung `reserved`, gabungkan invoice aktif **dan** `cart_items` berstatus `reserved` agar `qty` tidak lebih kecil dari total stok yang dipesan.

---

## 8. Kontrak API Target

| Method | Path | Middleware | Keterangan |
|---|---|---|---|
| GET | `/health` | publik | status + ping Dragonfly |
| POST | `/api/register`, `/api/login` | publik | auth token |
| POST | `/api/queue/join` | JWT | buat session; waiting/allowed |
| GET | `/api/queue/status?token=` | JWT | posisi, estimasi, atau `access_token` + `expires_in` |
| POST | `/api/queue/heartbeat` | JWT | `{"access_token":"..."}`, perpanjang lease 60s |
| POST | `/api/queue/leave` | JWT | `{"token":"..."}`, hapus sesi + promosi |
| POST | `/api/queue/validate` | JWT + QueueToken | validasi akses untuk gateway/API bisnis |
| GET | `/api/tickets`, `/api/tickets/:id` | JWT + QueueToken | list & detail tiket customer |
| POST | `/api/cart/items` | JWT + QueueToken | `{"ticket_id":1,"qty":2}` |
| GET | `/api/cart` | JWT + QueueToken | isi cart + sisa waktu |
| DELETE | `/api/cart/items/:ticket_id` | JWT + QueueToken | hapus 1 item + restore stok |
| DELETE | `/api/cart` | JWT + QueueToken | kosongkan cart + restore stok |
| POST | `/api/order` | JWT + QueueToken | cart → invoice + `invoice_items` |
| GET | `/api/my/invoices`, `/api/my/invoices/:id` | JWT + QueueToken | invoice milik user |
| GET | `/api/my/queue` | JWT + QueueToken | status antrean & posisi |
| GET/PATCH/DELETE | `/api/me` | JWT | profil sendiri (existing) |
| CRUD | `/api/admin/users`, `/api/admin/roles`, `/api/admin/permissions` | JWT + `user:manage`/`role:manage` | CRUD user, role, permission |
| CRUD | `/api/admin/tickets`, `PATCH /api/admin/tickets/:id/status` | JWT + `ticket:manage` | existing |
| GET/PATCH | `/api/admin/invoices`, `/api/admin/invoices/:id/status` | JWT + `invoice:manage` | kelola & bayar/selesaikan invoice |
| GET | `/api/admin/transactions` | JWT + `transaction:read` | existing |

**Dihapus/dideprecate (Fase 2):** `/api/tickets/:id/booking-token`, `/api/tickets/:id/invoices`, `/api/admin/tickets/:id/next`, `/api/admin/invoices/:id/done`.

Contoh response `/api/queue/join` (waiting):
```json
{"success":true,"message":"waiting","data":{"status":"waiting","session_id":"sess_...","queue_token":"q_...","position":1,"estimated_wait_seconds":300,"estimated_wait":"5 minutes"}}
```
Contoh `/api/queue/status` (allowed):
```json
{"success":true,"message":"allowed","data":{"status":"allowed","session_id":"sess_...","access_token":"acc_...","expires_in":59}}
```

---

## 9. Konfigurasi (`.env.example`, `config.go`, `docker-compose.yml`)

```env
QUEUE_MAX_ACTIVE=100
QUEUE_LEASE_SECONDS=60
QUEUE_ESTIMATE_SECONDS_PER_USER=300
CART_TTL_MINUTES=10
WORKER_INTERVAL_SECONDS=2
CART_EXPIRY_INTERVAL_SECONDS=5
```
Existing tetap: `DATABASE_URL`, `REDIS_ADDR`, `REDIS_PASSWORD`, `JWT_SECRET`, `RBAC_CACHE_TTL_SECONDS`, `LOG_*`, `OTEL_*`. Compose tetap menjalankan Dragonfly `--requirepass=${REDIS_PASSWORD}`; semua state antrean di Dragonfly (aman untuk banyak instance Go).

---

## 10. Startup, Worker & Shutdown

- `main.go` membuka DB + Dragonfly (ping), lalu `RebuildWaitingRoom(ctx)`:
  - expire cart `reserved` yang sudah lewat `expires_at` (restore stok),
  - bersihkan key `vq:*` stale, pastikan `vq:active`/`vq:waiting` hanya berisi sesi yang masih valid.
- `worker/promoter.go`: ticker `WORKER_INTERVAL_SECONDS` → buang active expired → `promote.lua` berulang sampai `active` penuh atau `waiting` kosong.
- `worker/cart_expiry.go`: ticker `CART_EXPIRY_INTERVAL_SECONDS` → `cart_expire.lua` → restore stok DB → hapus key user → `promote.lua`.
- Shutdown: hentikan ticker via `context.CancelFunc`, tunggu worker selesai, lalu `srv.Shutdown`.

---

## 11. Konsistensi, Keamanan & Risiko

- **Atomik**: semua transisi queue/cart di Lua; stok di Postgres memakai `FOR UPDATE` + guard `remaining >= qty` / `LEAST` + transaksi DB.
- **Idempoten**: status condition (`WHERE status='reserved'`, `cart_expire.lua` menandai `expired`) mencegah restore stok ganda saat worker restart / multi-instance.
- **Kompensasi**: kegagalan Dragonfly setelah commit DB diikuti restore stok + penandaan item `cancelled`; sebaliknya gagal DB setelah Lua dibatalkan.
- **Keamanan**: token acak `crypto/rand` 24–32 byte, tidak di-log; `X-Queue-Token` harus cocok dengan `user_id` JWT; rate limit `/join` & `/cart/items` berbasis Dragonfly; HTTPS + opsi cookie HttpOnly Secure untuk produksi.
- **Pemisahan lease vs checkout**: lease waiting room (60 detik) berbeda dari reservation cart (10 menit) dan timeout pembayaran invoice; jangan satukan.
- **Risiko**: perubahan kontrak API (breaking change dari flow lama) perlu update README & Postman; perlu integration test untuk race expiry vs order (order yang lewat TTL harus ditolak & stok dikembalikan tepat satu kali).

---

## 12. Checklist Implementasi

### Fase 1 — Refactor dasar (SELESAI)
- [x] Struktur `cmd/`, `internal/`, `migrations/`
- [x] Gin + GORM + validasi + envelope `success/message/data/errors`
- [x] JWT auth + middleware permission + RBAC cache Dragonfly
- [x] CRUD user, tiket, invoice, transaksi
- [x] Migration versi + seeder + Makefile + Dockerfile + docker-compose
- [x] Logger harian + OpenTelemetry opsional

### Fase 2 — Waiting room global & cart/order (TARGET)
- [ ] Migration `000008` (`carts`, `cart_items`, `invoice_items`, permission baru) + model + seeder
- [ ] `internal/queue/keys.go` & `scripts.go` (6 Lua script) + unit test
- [ ] `internal/queue/waiting_room.go`: Join, Status, Heartbeat, Leave, Validate, Promote
- [ ] `internal/middleware/queue_token.go` + `handler/queue_handler.go` + router queue & `/health`
- [ ] `worker/promoter.go` + `RebuildWaitingRoom` saat startup
- [ ] `internal/queue/cart.go` + `handler/cart_handler.go` + `handler/order_handler.go`
- [ ] Reservasi/restore stok, konversi cart → invoice + `invoice_items`, transaksi audit
- [ ] `worker/cart_expiry.go` (TTL 10 menit, reset state user, promosi antrean)
- [ ] Penyesuaian `ticket_service.go` (hitung `cart_items` reserved), CRUD role/permission, admin invoice
- [ ] Hapus/deprecate endpoint per-ticket queue lama; update README, `.env.example`, compose, Postman
- [ ] Integration test: 100 user + ke-101, lease/heartbeat, cart 10 menit → restore stok + promosi, anti oversell
- [ ] `go fmt ./...`, `go vet ./...`, `go test ./...`
