package model

import "time"

type Ticket struct {
	ID        int64      `gorm:"column:id;primaryKey"`
	Name      string     `gorm:"column:name"`
	Qty       int        `gorm:"column:qty"`
	Remaining int        `gorm:"column:remaining"`
	Price     int64      `gorm:"column:price"`
	StartDate time.Time  `gorm:"column:start_date;type:date"`
	EndDate   time.Time  `gorm:"column:end_date;type:date"`
	Status    string     `gorm:"column:status"`
	DeletedAt *time.Time `gorm:"column:deleted_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at"`
}

func (Ticket) TableName() string { return "tickets" }
