package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"antrian-api/internal/dto"
	"antrian-api/internal/service"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type WaitingRoom struct {
	DB              *gorm.DB
	RDB             *redis.Client
	MaxActive       int
	Lease           time.Duration
	EstimateSeconds int64
	CartTTL         time.Duration
}

func NewWaitingRoom(db *gorm.DB, rdb *redis.Client, maxActive int, lease time.Duration, estimateSeconds int64, cartTTL time.Duration) *WaitingRoom {
	if maxActive <= 0 {
		maxActive = 100
	}
	if lease <= 0 {
		lease = 60 * time.Second
	}
	if estimateSeconds <= 0 {
		estimateSeconds = 300
	}
	if cartTTL <= 0 {
		cartTTL = 10 * time.Minute
	}
	return &WaitingRoom{
		DB: db, RDB: rdb, MaxActive: maxActive,
		Lease: lease, EstimateSeconds: estimateSeconds, CartTTL: cartTTL,
	}
}

func nowMs() int64 { return time.Now().UnixMilli() }

func randomToken(prefix string, nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}

func scriptValues(res []interface{}) ([]string, error) {
	out := make([]string, len(res))
	for i, v := range res {
		switch t := v.(type) {
		case string:
			out[i] = t
		case int64:
			out[i] = strconv.FormatInt(t, 10)
		case []byte:
			out[i] = string(t)
		case nil:
			out[i] = ""
		default:
			out[i] = fmt.Sprint(t)
		}
	}
	return out, nil
}

func scriptInt(v interface{}) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case string:
		n, _ := strconv.ParseInt(t, 10, 64)
		return n
	default:
		return 0
	}
}

func formatEstimatedWait(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%d seconds", seconds)
	}
	m := seconds / 60
	if m < 60 {
		return fmt.Sprintf("%d minutes", m)
	}
	h := m / 60
	rem := m % 60
	if rem == 0 {
		return fmt.Sprintf("%d hours", h)
	}
	return fmt.Sprintf("%d hours %d minutes", h, rem)
}

// resolveOwnedSession finds a user's session only when the supplied token is
// actually the queue/access token stored in that session. It avoids cleanup
// when an unrelated or unknown token is used.
func (q *WaitingRoom) resolveOwnedSession(ctx context.Context, token string, userID int64) (string, bool) {
	sid, err := q.RDB.Get(ctx, UserKey(userID)).Result()
	if err != nil || sid == "" {
		return "", false
	}
	raw, err := q.RDB.HGetAll(ctx, SessionKey(sid)).Result()
	if err != nil || raw["user_id"] != strconv.FormatInt(userID, 10) {
		return "", false
	}
	if token == raw["queue_token"] || token == raw["access_token"] {
		return sid, true
	}
	return "", false
}

func (q *WaitingRoom) redisErr(ctx context.Context, op string, err error) error {
	if err == nil {
		err = errors.New("unexpected Redis response")
	}
	slog.ErrorContext(ctx, "dragonfly operation failed", "op", op, "error", err)
	return service.NewAppError(service.ErrUnavailable, "layanan antrean tidak tersedia: "+err.Error())
}

// Join membuat session baru, membersihkan sesi lama user, lalu menempatkan di active atau waiting.
func (q *WaitingRoom) Join(ctx context.Context, userID int64) (dto.QueueAccessResource, error) {
	if userID <= 0 {
		return dto.QueueAccessResource{}, service.NewAppError(service.ErrInvalidInput, "user tidak valid")
	}

	// Bersihkan sesi lama user (termasuk cart & reservasi stoknya) agar tidak ada slot/stok bocor.
	oldSid, err := q.RDB.Get(ctx, UserKey(userID)).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return dto.QueueAccessResource{}, q.redisErr(ctx, "join.get_user", err)
	}
	if oldSid != "" {
		if _, err := q.ReleaseSession(ctx, oldSid, userID, "", "force"); err != nil {
			return dto.QueueAccessResource{}, err
		}
	}

	sid, err := randomToken("sess_", 16)
	if err != nil {
		return dto.QueueAccessResource{}, err
	}
	qtok, err := randomToken("q_", 24)
	if err != nil {
		return dto.QueueAccessResource{}, err
	}
	atok, err := randomToken("acc_", 24)
	if err != nil {
		return dto.QueueAccessResource{}, err
	}
	now := nowMs()
	leaseMs := q.Lease.Milliseconds()

	res, err := joinScript.Run(ctx, q.RDB,
		[]string{KeyActive, KeyWaiting, KeySequence, UserKey(userID), SessionKey(sid), DataKey(qtok), DataKey(atok)},
		sid, qtok, atok, strconv.FormatInt(userID, 10), now, leaseMs, q.MaxActive,
	).Slice()
	if err != nil {
		return dto.QueueAccessResource{}, q.redisErr(ctx, "join.lua", err)
	}
	vals, err := scriptValues(res)
	if err != nil || len(vals) < 5 {
		return dto.QueueAccessResource{}, q.redisErr(ctx, "join.parse", err)
	}
	out := dto.QueueAccessResource{Status: vals[0], SessionID: sid}
	if vals[0] == "allowed" {
		out.AccessToken = vals[1]
		out.ExpiresIn = scriptInt(vals[3])/1000 - now/1000
	} else {
		out.QueueToken = vals[1]
		out.Position = scriptInt(vals[2])
		out.EstimatedWaitSeconds = out.Position * q.EstimateSeconds
		out.EstimatedWait = formatEstimatedWait(out.EstimatedWaitSeconds)
	}
	slog.InfoContext(ctx, "queue join", "user_id", userID, "session_id", sid, "status", out.Status, "position", out.Position)
	return out, nil
}

// Status membaca posisi/estimasi atau access_token (berlaku untuk queue_token maupun access_token).
func (q *WaitingRoom) Status(ctx context.Context, token string, userID int64) (dto.QueueAccessResource, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return dto.QueueAccessResource{}, service.NewAppError(service.ErrInvalidInput, "token wajib diisi")
	}
	sid, err := q.RDB.HGet(ctx, DataKey(token), "session_id").Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return dto.QueueAccessResource{}, q.redisErr(ctx, "status.hget_session", err)
	}
	ownedFallback := false
	if sid == "" {
		sid, ownedFallback = q.resolveOwnedSession(ctx, token, userID)
	}
	now := nowMs()
	res, err := statusScript.Run(ctx, q.RDB,
		[]string{DataKey(token), KeyActive, KeyWaiting, SessionKey(sid)},
		strconv.FormatInt(userID, 10), now, q.EstimateSeconds,
	).Slice()
	if err != nil {
		return dto.QueueAccessResource{}, q.redisErr(ctx, "status.lua", err)
	}
	vals, err := scriptValues(res)
	if err != nil || len(vals) < 7 {
		return dto.QueueAccessResource{}, q.redisErr(ctx, "status.parse", err)
	}
	if scriptInt(vals[0]) != 1 {
		switch vals[1] {
		case "forbidden":
			return dto.QueueAccessResource{}, service.NewAppError(service.ErrForbidden, "token bukan milik user ini")
		case "expired":
			if sid != "" {
				if _, err := q.ReleaseSession(ctx, sid, userID, token, "lease"); err != nil {
					return dto.QueueAccessResource{}, err
				}
			}
			return dto.QueueAccessResource{}, service.NewAppError(service.ErrNotFound, "sesi sudah expired")
		default:
			if ownedFallback && sid != "" {
				if _, err := q.ReleaseSession(ctx, sid, userID, token, "force"); err != nil {
					return dto.QueueAccessResource{}, err
				}
			}
			return dto.QueueAccessResource{}, service.NewAppError(service.ErrNotFound, "token tidak valid")
		}
	}
	out := dto.QueueAccessResource{
		Status:    vals[1],
		SessionID: vals[2],
		ExpiresIn: scriptInt(vals[5]),
	}
	if out.Status == "allowed" {
		out.AccessToken = vals[3]
	} else {
		out.QueueToken = vals[3]
		out.Position = scriptInt(vals[4])
		out.EstimatedWaitSeconds = scriptInt(vals[6])
		out.EstimatedWait = formatEstimatedWait(out.EstimatedWaitSeconds)
	}
	return out, nil
}

// Validate dipakai middleware & POST /api/queue/validate.
func (q *WaitingRoom) Validate(ctx context.Context, token string, userID int64) (dto.ValidateResource, error) {
	st, err := q.Status(ctx, token, userID)
	if err != nil {
		return dto.ValidateResource{}, err
	}
	if st.Status != "allowed" {
		return dto.ValidateResource{}, service.NewAppError(service.ErrForbidden, "akses antrean belum aktif")
	}
	return dto.ValidateResource{Valid: true, SessionID: st.SessionID, UserID: userID, ExpiresIn: st.ExpiresIn}, nil
}

func (q *WaitingRoom) Heartbeat(ctx context.Context, userID int64, accessToken string) (dto.HeartbeatResource, error) {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return dto.HeartbeatResource{}, service.NewAppError(service.ErrInvalidInput, "access_token wajib diisi")
	}
	raw, err := q.RDB.HGetAll(ctx, DataKey(accessToken)).Result()
	if err != nil {
		return dto.HeartbeatResource{}, q.redisErr(ctx, "heartbeat.hgetall", err)
	}
	sid := raw["session_id"]
	if sid == "" {
		if fallbackSID, owned := q.resolveOwnedSession(ctx, accessToken, userID); owned {
			if _, err := q.ReleaseSession(ctx, fallbackSID, userID, accessToken, "force"); err != nil {
				return dto.HeartbeatResource{}, err
			}
		}
		return dto.HeartbeatResource{}, service.NewAppError(service.ErrInvalidInput, "access_token tidak valid")
	}
	res, err := heartbeatScript.Run(ctx, q.RDB,
		[]string{DataKey(accessToken), KeyActive, SessionKey(sid)},
		sid, strconv.FormatInt(userID, 10), nowMs(), q.Lease.Milliseconds(),
	).Slice()
	if err != nil {
		return dto.HeartbeatResource{}, q.redisErr(ctx, "heartbeat.lua", err)
	}
	vals, err := scriptValues(res)
	if err != nil || len(vals) < 3 {
		return dto.HeartbeatResource{}, q.redisErr(ctx, "heartbeat.parse", err)
	}
	if scriptInt(vals[0]) != 1 {
		if vals[1] == "expired" {
			if sid := raw["session_id"]; sid != "" {
				if _, err := q.ReleaseSession(ctx, sid, userID, accessToken, "lease"); err != nil {
					return dto.HeartbeatResource{}, err
				}
			}
			return dto.HeartbeatResource{}, service.NewAppError(service.ErrForbidden, "lease sudah habis, silakan join ulang")
		}
		return dto.HeartbeatResource{}, service.NewAppError(service.ErrForbidden, "access_token tidak sesuai")
	}
	return dto.HeartbeatResource{ExpiresIn: scriptInt(vals[2])}, nil
}

// ReleaseSession menghapus state Dragonfly milik satu sesi secara atomik dan mengembalikan stok cart di DB.
// mode: leave | lease | cart | force
func (q *WaitingRoom) ReleaseSession(ctx context.Context, sessionID string, userID int64, token, mode string) (bool, error) {
	if sessionID == "" {
		return false, nil
	}
	sess, err := q.RDB.HGetAll(ctx, SessionKey(sessionID)).Result()
	if err != nil {
		return false, q.redisErr(ctx, "release.hgetall", err)
	}
	if len(sess) == 0 {
		return false, nil
	}
	if userID == 0 {
		userID, _ = strconv.ParseInt(sess["user_id"], 10, 64)
	}
	now := nowMs()
	res, err := releaseScript.Run(ctx, q.RDB,
		[]string{
			KeyActive, KeyWaiting, KeyCartExpiry, SessionKey(sessionID),
			UserKey(userID), CartKey(sessionID), CartItemsKey(sessionID),
			DataKey(sess["queue_token"]), DataKey(sess["access_token"]),
		},
		sessionID, strconv.FormatInt(userID, 10), token, now, mode,
	).Slice()
	if err != nil {
		return false, q.redisErr(ctx, "release.lua", err)
	}
	vals, err := scriptValues(res)
	if err != nil || len(vals) < 3 || scriptInt(vals[0]) != 1 {
		return false, nil
	}
	if err := q.releaseCartDB(ctx, sessionID, "CART_EXPIRED", "Sesi berakhir; reservasi cart dibatalkan"); err != nil {
		slog.ErrorContext(ctx, "release cart db failed", "session_id", sessionID, "error", err)
		return true, err
	}
	slog.InfoContext(ctx, "session released", "session_id", sessionID, "user_id", userID, "mode", mode)
	return true, nil
}

// DeleteToken menghapus data token tertentu dari storage Redis (vq:data:{token}).
// Digunakan saat ingin membatalkan satu token tanpa harus melewati Leave session penuh.
func (q *WaitingRoom) DeleteToken(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return service.NewAppError(service.ErrInvalidInput, "token wajib diisi")
	}
	if err := q.RDB.Del(ctx, DataKey(token)).Err(); err != nil {
		return q.redisErr(ctx, "delete_token", err)
	}
	slog.InfoContext(ctx, "token deleted from redis", "token", token)
	return nil
}

func (q *WaitingRoom) Leave(ctx context.Context, token string, userID int64) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return service.NewAppError(service.ErrInvalidInput, "token wajib diisi")
	}
	raw, err := q.RDB.HGetAll(ctx, DataKey(token)).Result()
	if err != nil {
		return q.redisErr(ctx, "leave.hgetall", err)
	}
	if len(raw) == 0 || raw["user_id"] != strconv.FormatInt(userID, 10) {
		return service.NewAppError(service.ErrForbidden, "token tidak sesuai")
	}
	sid := raw["session_id"]
	released, err := q.ReleaseSession(ctx, sid, userID, token, "leave")
	if err != nil {
		return err
	}
	if !released {
		return service.NewAppError(service.ErrNotFound, "sesi tidak ditemukan")
	}
	if _, err := q.Promote(ctx); err != nil {
		return err
	}
	return nil
}

// Promote memindahkan user waiting ke active selama slot tersedia.
func (q *WaitingRoom) Promote(ctx context.Context) (int, error) {
	promoted := 0
	stale := 0
	for {
		sids, err := q.RDB.ZRange(ctx, KeyWaiting, 0, 0).Result()
		if err != nil {
			return promoted, q.redisErr(ctx, "promote.zrange", err)
		}
		if len(sids) == 0 {
			return promoted, nil
		}
		sid := sids[0]
		session, err := q.RDB.HGetAll(ctx, SessionKey(sid)).Result()
		if err != nil {
			return promoted, q.redisErr(ctx, "promote.hgetall", err)
		}
		atok, err := randomToken("acc_", 24)
		if err != nil {
			return promoted, err
		}
		queueTokenKey := DataKey(session["queue_token"])
		res, err := promoteOneScript.Run(ctx, q.RDB,
			[]string{KeyActive, KeyWaiting, SessionKey(sid), DataKey(atok), queueTokenKey},
			nowMs(), q.Lease.Milliseconds(), q.MaxActive, sid, atok,
		).Slice()
		if err != nil {
			return promoted, q.redisErr(ctx, "promote.lua", err)
		}
		if len(res) == 0 {
			return promoted, q.redisErr(ctx, "promote.parse", nil)
		}
		switch scriptInt(res[0]) {
		case 0:
			return promoted, nil
		case 1:
			vals, err := scriptValues(res)
			if err != nil || len(vals) < 4 {
				return promoted, q.redisErr(ctx, "promote.parse", err)
			}
			uid, _ := strconv.ParseInt(vals[2], 10, 64)
			slog.InfoContext(ctx, "session promoted to active", "session_id", vals[1], "user_id", uid)
			promoted++
			stale = 0
			if promoted >= q.MaxActive {
				return promoted, nil
			}
		default:
			stale++
			if stale >= 50 {
				return promoted, nil
			}
		}
	}
}

// ReleaseExpiredLeases membersihkan active session yang lease-nya habis, melepaskan cart, lalu mempromosikan antrean.
func (q *WaitingRoom) ReleaseExpiredLeases(ctx context.Context) (int, error) {
	now := nowMs()
	sids, err := q.RDB.ZRangeByScore(ctx, KeyActive, &redis.ZRangeBy{Min: "-inf", Max: strconv.FormatInt(now, 10), Count: 50}).Result()
	if err != nil {
		return 0, q.redisErr(ctx, "expiry.zrange", err)
	}
	released := 0
	for _, sid := range sids {
		ok, err := q.ReleaseSession(ctx, sid, 0, "", "lease")
		if err != nil {
			return released, err
		}
		if ok {
			released++
		}
	}
	if released > 0 {
		if _, err := q.Promote(ctx); err != nil {
			return released, err
		}
	}
	return released, nil
}

// RebuildWaitingRoom menyelaraskan state saat startup (tidak menyimpan state queue di RAM aplikasi).
func (q *WaitingRoom) RebuildWaitingRoom(ctx context.Context) error {
	keys, err := q.RDB.Keys(ctx, "vq:*").Result()
	if err != nil {
		return q.redisErr(ctx, "rebuild.keys", err)
	}
	if len(keys) == 0 {
		// Dragonfly kosong (mis. restart): lepaskan semua reservasi cart yang masih open agar stok tidak bocor.
		if err := q.expireStaleDBCarts(ctx, time.Now()); err != nil {
			return err
		}
		slog.InfoContext(ctx, "dragonfly empty; stale db carts released")
		return nil
	}

	// Buang anggota active/waiting yang session hash-nya sudah tidak ada.
	for _, key := range []string{KeyActive, KeyWaiting, KeyCartExpiry} {
		members, err := q.RDB.ZRange(ctx, key, 0, -1).Result()
		if err != nil {
			return q.redisErr(ctx, "rebuild.zrange", err)
		}
		for _, sid := range members {
			exists, err := q.RDB.Exists(ctx, SessionKey(sid)).Result()
			if err != nil {
				return q.redisErr(ctx, "rebuild.exists", err)
			}
			if exists == 0 {
				_ = q.RDB.ZRem(ctx, key, sid).Err()
			}
		}
	}
	if _, err := q.ReleaseExpiredLeases(ctx); err != nil {
		return err
	}
	if err := q.expireStaleDBCarts(ctx, time.Now()); err != nil {
		return err
	}
	return nil
}
