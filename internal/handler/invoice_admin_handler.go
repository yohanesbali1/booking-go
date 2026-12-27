package handler

import (
	"net/http"
	"strconv"

	"antrian-api/internal/dto"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

type InvoiceAdminHandler struct {
	Service *service.InvoiceAdminService
}

func NewInvoiceAdminHandler(s *service.InvoiceAdminService) *InvoiceAdminHandler {
	return &InvoiceAdminHandler{Service: s}
}

func (h *InvoiceAdminHandler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	rows, err := h.Service.List(c.Request.Context(), c.Query("status"), limit, offset)
	if err != nil {
		handleAppError(c, err)
		return
	}
	out := make([]dto.InvoiceResource, 0, len(rows))
	for _, r := range rows {
		out = append(out, dto.InvoiceResource{
			ID: r.ID, InvoiceNo: r.InvoiceNo, TicketID: r.TicketID,
			Amount: r.Amount, Status: r.Status, IssuedAt: r.IssuedAt, CalledAt: r.CalledAt,
		})
	}
	dto.Success(c, http.StatusOK, "ok", out)
}

func (h *InvoiceAdminHandler) GetByID(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	inv, items, err := h.Service.GetByID(c.Request.Context(), id)
	if err != nil {
		handleAppError(c, err)
		return
	}
	its := make([]dto.InvoiceItemResource, 0, len(items))
	for _, it := range items {
		its = append(its, dto.InvoiceItemResource{
			TicketID: it.TicketID, TicketName: it.TicketName,
			Qty: it.Qty, UnitPrice: it.UnitPrice, Subtotal: it.Subtotal,
		})
	}
	dto.Success(c, http.StatusOK, "ok", gin.H{"invoice": inv, "items": its})
}

func (h *InvoiceAdminHandler) UpdateStatus(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "status wajib diisi", nil)
		return
	}
	inv, err := h.Service.UpdateStatus(c.Request.Context(), id, req.Status)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "status invoice diperbarui", dto.InvoiceResource{
		ID: inv.ID, InvoiceNo: inv.InvoiceNo, TicketID: inv.TicketID,
		Amount: inv.Amount, Status: inv.Status, IssuedAt: inv.IssuedAt, CalledAt: inv.CalledAt,
	})
}
