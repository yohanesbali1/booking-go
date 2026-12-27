package model

import "time"

type Transaction struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	InvoiceID *int64    `gorm:"column:invoice_id"`
	UserID    int64     `gorm:"column:user_id"`
	TicketID  *int64    `gorm:"column:ticket_id"`
	Type      string    `gorm:"column:type"`
	Status    string    `gorm:"column:status"`
	Amount    int64     `gorm:"column:amount"`
	Note      string    `gorm:"column:note"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (Transaction) TableName() string { return "transactions" }
