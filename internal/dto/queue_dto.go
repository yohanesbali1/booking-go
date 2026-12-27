package dto

type HeartbeatRequest struct {
	AccessToken string `json:"access_token" binding:"required"`
}

type LeaveRequest struct {
	Token string `json:"token" binding:"required"`
}

type DeleteTokenRequest struct {
	Token string `json:"token" binding:"required"`
}

type QueueAccessResource struct {
	Status               string `json:"status"`
	SessionID            string `json:"session_id"`
	QueueToken           string `json:"queue_token,omitempty"`
	AccessToken          string `json:"access_token,omitempty"`
	Position             int64  `json:"position,omitempty"`
	EstimatedWaitSeconds int64  `json:"estimated_wait_seconds,omitempty"`
	EstimatedWait        string `json:"estimated_wait,omitempty"`
	ExpiresIn            int64  `json:"expires_in,omitempty"`
}

type HeartbeatResource struct {
	ExpiresIn int64 `json:"expires_in"`
}

type ValidateResource struct {
	Valid     bool   `json:"valid"`
	SessionID string `json:"session_id"`
	UserID    int64  `json:"user_id"`
	ExpiresIn int64  `json:"expires_in"`
}
