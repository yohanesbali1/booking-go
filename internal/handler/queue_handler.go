package handler

import (
	"net/http"
	"strings"

	"antrian-api/internal/dto"
	"antrian-api/internal/middleware"
	"antrian-api/internal/queue"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

type QueueHandler struct {
	Room *queue.WaitingRoom
}

func NewQueueHandler(room *queue.WaitingRoom) *QueueHandler {
	return &QueueHandler{Room: room}
}

func (h *QueueHandler) Join(c *gin.Context) {
	res, err := h.Room.Join(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		handleAppError(c, err)
		return
	}
	msg := "akses diberikan"
	if res.Status == "waiting" {
		msg = "masuk antrean"
	}
	dto.Success(c, http.StatusOK, msg, res)
}

func (h *QueueHandler) Status(c *gin.Context) {
	token := strings.TrimSpace(c.Query("token"))
	if token == "" {
		token = strings.TrimSpace(c.GetHeader("X-Queue-Token"))
	}
	res, err := h.Room.Status(c.Request.Context(), token, middleware.UserID(c))
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", res)
}

func (h *QueueHandler) Heartbeat(c *gin.Context) {
	var req dto.HeartbeatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "access_token wajib diisi", nil)
		return
	}
	res, err := h.Room.Heartbeat(c.Request.Context(), middleware.UserID(c), req.AccessToken)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", res)
}

func (h *QueueHandler) Leave(c *gin.Context) {
	var req dto.LeaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "token wajib diisi", nil)
		return
	}
	if err := h.Room.Leave(c.Request.Context(), req.Token, middleware.UserID(c)); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "sesi diakhiri", gin.H{"status": "left"})
}

// DeleteToken menghapus satu token dari storage Redis (vq:data:{token}) berdasarkan token yang dikirim.
func (h *QueueHandler) DeleteToken(c *gin.Context) {
	var req dto.DeleteTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "token wajib diisi", nil)
		return
	}
	if err := h.Room.DeleteToken(c.Request.Context(), req.Token); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "token dihapus dari redis", gin.H{"status": "deleted", "token": req.Token})
}

func (h *QueueHandler) Validate(c *gin.Context) {
	res, err := h.Room.Validate(c.Request.Context(), middleware.QueueTokenValue(c), middleware.UserID(c))
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", res)
}

// Health memeriksa koneksi Dragonfly (dipanggil dari router root/health).
func (h *QueueHandler) Health(c *gin.Context) {
	if err := h.Room.RDB.Ping(c.Request.Context()).Err(); err != nil {
		handleAppError(c, service.NewAppError(service.ErrUnavailable, "dragonfly tidak tersedia"))
		return
	}
	dto.Success(c, http.StatusOK, "ok", gin.H{"status": "healthy", "dragonfly": "up"})
}
