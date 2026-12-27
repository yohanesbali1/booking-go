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

type InvoiceDetailResource struct {
	ID        int64                 `json:"id"`
	InvoiceNo string                `json:"invoice_no"`
	TicketID  *int64                `json:"ticket_id,omitempty"`
	Amount    int64                 `json:"amount"`
	IssuedAt  time.Time             `json:"issued_at"`
	CalledAt  *time.Time            `json:"called_at,omitempty"`
	Items     []InvoiceItemResource `json:"items"`
}
