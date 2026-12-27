package queue

import "fmt"

const (
	KeyActive     = "vq:active"
	KeyWaiting    = "vq:waiting"
	KeySequence   = "vq:sequence"
	KeyCartExpiry = "vq:cart:expiry"
)

func SessionKey(sessionID string) string { return "vq:session:" + sessionID }
func DataKey(token string) string        { return "vq:data:" + token }
func UserKey(userID int64) string        { return fmt.Sprintf("vq:user:%d", userID) }
func CartKey(sessionID string) string    { return "vq:cart:" + sessionID }
func CartItemsKey(sessionID string) string {
	return "vq:cart:" + sessionID + ":items"
}
