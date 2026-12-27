package model

import "time"

type Cart struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	SessionID string    `gorm:"column:session_id"`
	UserID    int64     `gorm:"column:user_id"`
	Status    string    `gorm:"column:status"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (Cart) TableName() string { return "carts" }

type CartItem struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	CartID    int64     `gorm:"column:cart_id"`
	UserID    int64     `gorm:"column:user_id"`
	TicketID  int64     `gorm:"column:ticket_id"`
	Qty       int       `gorm:"column:qty"`
	UnitPrice int64     `gorm:"column:unit_price"`
	Status    string    `gorm:"column:status"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (CartItem) TableName() string { return "cart_items" }

type InvoiceItem struct {
	ID         int64  `gorm:"column:id;primaryKey"`
	InvoiceID  int64  `gorm:"column:invoice_id"`
	TicketID   int64  `gorm:"column:ticket_id"`
	TicketName string `gorm:"column:ticket_name"`
	Qty        int    `gorm:"column:qty"`
	UnitPrice  int64  `gorm:"column:unit_price"`
	Subtotal   int64  `gorm:"column:subtotal"`
}

func (InvoiceItem) TableName() string { return "invoice_items" }
