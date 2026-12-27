package handler

import (
	"net/http"
	"strconv"

	"antrian-api/internal/dto"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

type TicketHandler struct {
	Service *service.TicketService
}

func NewTicketHandler(s *service.TicketService) *TicketHandler {
	return &TicketHandler{Service: s}
}

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		dto.BadRequest(c, "id tidak valid", nil)
		return 0, false
	}
	return id, true
}

func (h *TicketHandler) Create(c *gin.Context) {
	var req dto.CreateTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "data tiket tidak valid", nil)
		return
	}
	ticket, err := h.Service.Create(c.Request.Context(), req)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusCreated, "tiket dibuat", service.TicketToResource(ticket))
}

func (h *TicketHandler) GetByID(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	ticket, err := h.Service.GetByID(c.Request.Context(), id, false)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", service.TicketToResource(ticket))
}

func (h *TicketHandler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req dto.UpdateTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "data tiket tidak valid", nil)
		return
	}
	ticket, err := h.Service.Update(c.Request.Context(), id, req)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "tiket diperbarui", service.TicketToResource(ticket))
}

func (h *TicketHandler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Service.Delete(c.Request.Context(), id); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "tiket dihapus", gin.H{"id": id})
}

func (h *TicketHandler) UpdateStatus(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req dto.UpdateTicketStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "status harus draft, active, atau closed", nil)
		return
	}
	if err := h.Service.UpdateStatus(c.Request.Context(), id, req.Status); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "status tiket diperbarui", gin.H{"id": id, "status": req.Status})
}

func (h *TicketHandler) ListReady(c *gin.Context) { h.list(c, true) }
func (h *TicketHandler) ListAll(c *gin.Context)   { h.list(c, false) }

func (h *TicketHandler) list(c *gin.Context, readyOnly bool) {
	var filter dto.TicketFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		dto.BadRequest(c, "filter tidak valid", nil)
		return
	}
	tickets, err := h.Service.List(c.Request.Context(), filter, readyOnly)
	if err != nil {
		handleAppError(c, err)
		return
	}
	resources := make([]dto.TicketResource, 0, len(tickets))
	for _, t := range tickets {
		resources = append(resources, service.TicketToResource(t))
	}
	dto.Success(c, http.StatusOK, "ok", resources)
}
