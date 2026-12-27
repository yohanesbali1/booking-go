package handler

import (
	"net/http"
	"strconv"

	"antrian-api/internal/dto"
	"antrian-api/internal/middleware"
	"antrian-api/internal/queue"

	"github.com/gin-gonic/gin"
)

type CartHandler struct {
	Room *queue.WaitingRoom
}

func NewCartHandler(room *queue.WaitingRoom) *CartHandler {
	return &CartHandler{Room: room}
}

func (h *CartHandler) AddItem(c *gin.Context) {
	var req dto.AddCartItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "ticket_id dan qty wajib diisi", nil)
		return
	}
	sessionID := middleware.QueueSessionID(c)
	res, err := h.Room.AddItem(c.Request.Context(), sessionID, middleware.UserID(c), middleware.QueueTokenValue(c), req.TicketID, req.Qty)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ditambahkan ke cart", res)
}

func (h *CartHandler) GetCart(c *gin.Context) {
	res, err := h.Room.GetCart(c.Request.Context(), middleware.QueueSessionID(c), middleware.UserID(c))
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", res)
}

func (h *CartHandler) RemoveItem(c *gin.Context) {
	ticketID, err := strconv.ParseInt(c.Param("ticket_id"), 10, 64)
	if err != nil || ticketID <= 0 {
		dto.BadRequest(c, "ticket_id tidak valid", nil)
		return
	}
	if err := h.Room.RemoveItems(c.Request.Context(), middleware.QueueSessionID(c), middleware.UserID(c), ticketID); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "item dihapus dari cart", gin.H{"status": "removed", "ticket_id": ticketID})
}

func (h *CartHandler) ClearCart(c *gin.Context) {
	if err := h.Room.RemoveItems(c.Request.Context(), middleware.QueueSessionID(c), middleware.UserID(c), 0); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "cart dikosongkan", gin.H{"status": "cleared"})
}

func (h *CartHandler) Order(c *gin.Context) {
	var req dto.OrderRequest
	_ = c.ShouldBindJSON(&req)
	res, err := h.Room.Order(c.Request.Context(), middleware.QueueSessionID(c), middleware.UserID(c), middleware.QueueTokenValue(c), req.Note)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusCreated, "order dibuat", res)
}
