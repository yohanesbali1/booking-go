package queue

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestQueueTokenLifecycleAgainstRedis(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set REDIS_TEST_ADDR to run the Redis integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: os.Getenv("REDIS_TEST_PASSWORD"),
	})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}

	userID := time.Now().UnixNano()
	room := NewWaitingRoom(nil, rdb, 1, time.Minute, 300, time.Minute)
	room.MaxActive = 0

	joined, err := room.Join(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		session, _ := rdb.HGetAll(ctx, SessionKey(joined.SessionID)).Result()
		_ = rdb.Del(ctx,
			UserKey(userID), SessionKey(joined.SessionID),
			DataKey(joined.QueueToken), DataKey(session["access_token"]),
		).Err()
		_ = rdb.ZRem(ctx, KeyActive, joined.SessionID).Err()
		_ = rdb.ZRem(ctx, KeyWaiting, joined.SessionID).Err()
	}()

	status, err := room.Status(ctx, joined.QueueToken, userID)
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != "waiting" {
		t.Fatalf("initial status = %q, want waiting", status.Status)
	}

	room.MaxActive = 1
	promoted, err := room.Promote(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if promoted != 1 {
		t.Fatalf("promoted = %d, want 1", promoted)
	}

	status, err = room.Status(ctx, joined.QueueToken, userID)
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != "allowed" || status.AccessToken == "" {
		t.Fatalf("promoted status = %#v, want allowed with access token", status)
	}

	session, err := rdb.HGetAll(ctx, SessionKey(joined.SessionID)).Result()
	if err != nil {
		t.Fatal(err)
	}
	uid := strconv.FormatInt(userID, 10)

	// Simulate an expired access lease while cart data still exists. The
	// endpoint-style Validate path must release the session and cart state.
	if err := rdb.HSet(ctx, CartKey(joined.SessionID),
		"session_id", joined.SessionID,
		"user_id", uid,
		"status", "open",
	).Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.HSet(ctx, CartItemsKey(joined.SessionID), "1", "2").Err(); err != nil {
		t.Fatal(err)
	}
	expiredAt := nowMs() - 1
	if err := rdb.ZAdd(ctx, KeyActive, redis.Z{Score: float64(expiredAt), Member: joined.SessionID}).Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.ZAdd(ctx, KeyCartExpiry, redis.Z{Score: float64(expiredAt), Member: joined.SessionID}).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := room.Validate(ctx, session["access_token"], userID); err == nil {
		t.Fatal("Validate succeeded for an expired access lease")
	}
	for _, key := range []string{
		SessionKey(joined.SessionID),
		DataKey(session["access_token"]),
		DataKey(session["queue_token"]),
		CartKey(joined.SessionID),
		CartItemsKey(joined.SessionID),
		UserKey(userID),
	} {
		exists, err := rdb.Exists(ctx, key).Result()
		if err != nil {
			t.Fatal(err)
		}
		if exists != 0 {
			t.Fatalf("key %q still exists after expired access cleanup", key)
		}
	}
	if exists, err := rdb.ZScore(ctx, KeyActive, joined.SessionID).Result(); err == nil || exists != 0 {
		t.Fatal("session still exists in active set after expired access cleanup")
	}
	if exists, err := rdb.ZScore(ctx, KeyCartExpiry, joined.SessionID).Result(); err == nil || exists != 0 {
		t.Fatal("cart still exists in expiry set after expired access cleanup")
	}

	// Also simulate the access-token data key disappearing before an
	// Order/cart request. The owned session fallback must still clean it.
	joinedAgain, err := room.Join(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if joinedAgain.Status != "allowed" {
		t.Fatalf("second join status = %q, want allowed", joinedAgain.Status)
	}
	if err := rdb.HSet(ctx, CartKey(joinedAgain.SessionID),
		"session_id", joinedAgain.SessionID,
		"user_id", uid,
		"status", "open",
	).Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Del(ctx, DataKey(joinedAgain.AccessToken)).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := room.Validate(ctx, joinedAgain.AccessToken, userID); err == nil {
		t.Fatal("Validate succeeded after the owned access-token key disappeared")
	}
	for _, key := range []string{
		SessionKey(joinedAgain.SessionID),
		CartKey(joinedAgain.SessionID),
		UserKey(userID),
	} {
		exists, err := rdb.Exists(ctx, key).Result()
		if err != nil {
			t.Fatal(err)
		}
		if exists != 0 {
			t.Fatalf("key %q still exists after missing-token cleanup", key)
		}
	}
}
