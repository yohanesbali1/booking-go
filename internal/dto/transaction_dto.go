package dto

import "time"

type InvoiceResource struct {
	ID        int64                 `json:"id"`
	InvoiceNo string                `json:"invoice_no"`
	TicketID  *int64                `json:"ticket_id,omitempty"`
	Amount    int64                 `json:"amount"`
	Status    string                `json:"status"`
	IssuedAt  time.Time             `json:"issued_at"`
	CalledAt  *time.Time            `json:"called_at,omitempty"`
	Items     []InvoiceItemResource `json:"items,omitempty"`
}

type TransactionResource struct {
	ID        int64     `json:"id"`
	InvoiceID *int64    `json:"invoice_id,omitempty"`
	UserID    int64     `json:"user_id"`
	TicketID  *int64    `json:"ticket_id,omitempty"`
	Type      string    `json:"type"`
	Status    string    `json:"status"`
	Amount    int64     `json:"amount"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type AdminTransactionFilter struct {
	UserID   string `form:"user_id"`
	TicketID string `form:"ticket_id"`
	Status   string `form:"status"`
	Type     string `form:"type"`
	DateFrom string `form:"date_from"`
	DateTo   string `form:"date_to"`
	Limit    string `form:"limit"`
	Page     string `form:"page"`
}

type TransactionSummaryResource struct {
	TotalTransactions int64 `json:"total_transactions"`
	TotalAmount       int64 `json:"total_amount"`
}
