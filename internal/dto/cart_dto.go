package dto

import "time"

type AddCartItemRequest struct {
	TicketID int64 `json:"ticket_id" binding:"required,gt=0"`
	Qty      int   `json:"qty" binding:"required,gt=0,max=1000"`
}

type CartItemResource struct {
	TicketID   int64  `json:"ticket_id"`
	TicketName string `json:"ticket_name"`
	Qty        int    `json:"qty"`
	UnitPrice  int64  `json:"unit_price"`
	Subtotal   int64  `json:"subtotal"`
}

type CartResource struct {
	SessionID   string             `json:"session_id"`
	Items       []CartItemResource `json:"items"`
	TotalQty    int                `json:"total_qty"`
	TotalAmount int64              `json:"total_amount"`
	ExpiresAt   time.Time          `json:"expires_at"`
	ExpiresIn   int64              `json:"expires_in"`
}

type OrderRequest struct {
	Note string `json:"note"`
}

type InvoiceItemResource struct {
	TicketID   int64  `json:"ticket_id"`
	TicketName string `json:"ticket_name"`
	Qty        int    `json:"qty"`
	UnitPrice  int64  `json:"unit_price"`
	Subtotal   int64  `json:"subtotal"`
}

type OrderResource struct {
	InvoiceID int64                 `json:"invoice_id"`
	InvoiceNo string                `json:"invoice_no"`
	Amount    int64                 `json:"amount"`
	Status    string                `json:"status"`
	Items     []InvoiceItemResource `json:"items"`
}
