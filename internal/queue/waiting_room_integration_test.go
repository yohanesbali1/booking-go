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
	released, err := releaseScript.Run(ctx, rdb, []string{
		KeyActive, KeyWaiting, KeyCartExpiry, SessionKey(joined.SessionID),
		UserKey(userID), CartKey(joined.SessionID), CartItemsKey(joined.SessionID),
		DataKey(session["queue_token"]), DataKey(session["access_token"]),
	}, joined.SessionID, uid, "", nowMs(), "force").Slice()
	if err != nil {
		t.Fatal(err)
	}
	if len(released) == 0 || scriptInt(released[0]) != 1 {
		t.Fatalf("release result = %v, want success", released)
	}
}
