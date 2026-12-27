package dto

type CreateTicketRequest struct {
	Name      string `json:"name" binding:"required"`
	Qty       int    `json:"qty" binding:"required,gt=0,max=1000000"`
	Price     int64  `json:"price" binding:"gte=0"`
	StartDate string `json:"start_date" binding:"required"`
	EndDate   string `json:"end_date" binding:"required"`
	Status    string `json:"status" binding:"required,oneof=draft active closed"`
}

type UpdateTicketRequest struct {
	Name      string `json:"name" binding:"required"`
	Qty       int    `json:"qty" binding:"required,gt=0,max=1000000"`
	Price     int64  `json:"price" binding:"gte=0"`
	StartDate string `json:"start_date" binding:"required"`
	EndDate   string `json:"end_date" binding:"required"`
	Status    string `json:"status" binding:"required,oneof=draft active closed"`
}

type UpdateTicketStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=draft active closed"`
}

type TicketResource struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Qty       int    `json:"qty"`
	Remaining int    `json:"remaining"`
	Price     int64  `json:"price"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Status    string `json:"status"`
}

type TicketFilter struct {
	StartDate string `form:"start_date"`
	EndDate   string `form:"end_date"`
	Qty       string `form:"qty"`
	Status    string `form:"status"`
}
