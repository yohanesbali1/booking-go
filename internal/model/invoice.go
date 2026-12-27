package model

import "time"

type Invoice struct {
	ID              int64      `gorm:"column:id;primaryKey"`
	InvoiceNo       string     `gorm:"column:invoice_no"`
	UserID          int64      `gorm:"column:user_id"`
	TicketID        *int64     `gorm:"column:ticket_id"`
	Amount          int64      `gorm:"column:amount"`
	Status          string     `gorm:"column:status"`
	CalledAt        *time.Time `gorm:"column:called_at"`
	PromotedAt      *time.Time `gorm:"column:promoted_at"`
	BookingTokenJTI string     `gorm:"column:booking_token_jti"`
	Source          string     `gorm:"column:source"`
	IssuedAt        time.Time  `gorm:"column:issued_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (Invoice) TableName() string { return "invoices" }
