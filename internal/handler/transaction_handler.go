package handler

import (
	"net/http"
	"strconv"

	"antrian-api/internal/dto"
	"antrian-api/internal/middleware"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

type TransactionHandler struct {
	Service *service.TransactionService
}

func NewTransactionHandler(s *service.TransactionService) *TransactionHandler {
	return &TransactionHandler{Service: s}
}

func parseLimitOffset(c *gin.Context) (int, int) {
	limit := 20
	offset := 0
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	if v := c.Query("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			offset = (n - 1) * limit
		}
	}
	return limit, offset
}

func (h *TransactionHandler) MyTransactions(c *gin.Context) {
	limit, offset := parseLimitOffset(c)
	rows, err := h.Service.ListByUser(c.Request.Context(), middleware.UserID(c), limit, offset)
	if err != nil {
		dto.InternalError(c, "database error")
		return
	}
	out := make([]dto.TransactionResource, 0, len(rows))
	for _, r := range rows {
		out = append(out, service.TransactionToResource(r))
	}
	dto.Success(c, http.StatusOK, "ok", out)
}

func (h *TransactionHandler) MyInvoices(c *gin.Context) {
	limit, offset := parseLimitOffset(c)
	rows, err := h.Service.ListInvoicesByUser(c.Request.Context(), middleware.UserID(c), limit, offset)
	if err != nil {
		dto.InternalError(c, "database error")
		return
	}
	out := make([]dto.InvoiceResource, 0, len(rows))
	for _, r := range rows {
		out = append(out, service.InvoiceToResource(r))
	}
	dto.Success(c, http.StatusOK, "ok", out)
}

func (h *TransactionHandler) MyInvoiceDetail(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	inv, items, err := h.Service.GetInvoiceByIDForUser(c.Request.Context(), middleware.UserID(c), id)
	if err != nil {
		handleAppError(c, err)
		return
	}
	out := service.InvoiceToResource(inv)
	out.Items = make([]dto.InvoiceItemResource, 0, len(items))
	for _, item := range items {
		out.Items = append(out.Items, dto.InvoiceItemResource{
			TicketID: item.TicketID, TicketName: item.TicketName,
			Qty: item.Qty, UnitPrice: item.UnitPrice, Subtotal: item.Subtotal,
		})
	}
	dto.Success(c, http.StatusOK, "ok", out)
}

func (h *TransactionHandler) AdminList(c *gin.Context) {
	var q dto.AdminTransactionFilter
	if err := c.ShouldBindQuery(&q); err != nil {
		dto.BadRequest(c, "filter tidak valid", nil)
		return
	}
	rows, summary, err := h.Service.ListAdmin(c.Request.Context(), q)
	if err != nil {
		handleAppError(c, err)
		return
	}
	out := make([]dto.TransactionResource, 0, len(rows))
	for _, r := range rows {
		out = append(out, service.TransactionToResource(r))
	}
	dto.Success(c, http.StatusOK, "ok", gin.H{
		"items":   out,
		"summary": summary,
	})
}
