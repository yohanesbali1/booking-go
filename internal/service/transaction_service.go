package service

import (
	"context"

	"antrian-api/internal/dto"
	"antrian-api/internal/model"

	"gorm.io/gorm"
)

type TransactionService struct {
	DB *gorm.DB
}

func NewTransactionService(db *gorm.DB) *TransactionService { return &TransactionService{DB: db} }

func (s *TransactionService) ListInvoicesByUser(ctx context.Context, userID int64, limit, offset int) ([]model.Invoice, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var rows []model.Invoice
	err := s.DB.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("id desc").Limit(limit).Offset(offset).
		Find(&rows).Error
	return rows, err
}

func (s *TransactionService) GetInvoiceByIDForUser(ctx context.Context, userID, invoiceID int64) (model.Invoice, []model.InvoiceItem, error) {
	var inv model.Invoice
	err := s.DB.WithContext(ctx).Where("id = ? AND user_id = ?", invoiceID, userID).First(&inv).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return model.Invoice{}, nil, NewAppError(ErrNotFound, "invoice tidak ditemukan")
		}
		return model.Invoice{}, nil, err
	}
	var items []model.InvoiceItem
	if err := s.DB.WithContext(ctx).Where("invoice_id = ?", invoiceID).Order("id asc").Find(&items).Error; err != nil {
		return model.Invoice{}, nil, err
	}
	return inv, items, nil
}

func InvoiceToResource(m model.Invoice) dto.InvoiceResource {
	return dto.InvoiceResource{ID: m.ID, InvoiceNo: m.InvoiceNo, TicketID: m.TicketID, Amount: m.Amount, Status: m.Status, IssuedAt: m.IssuedAt, CalledAt: m.CalledAt}
}

func InvoiceToDetailResource(m model.Invoice) dto.InvoiceDetailResource {
	return dto.InvoiceDetailResource{ID: m.ID, InvoiceNo: m.InvoiceNo, TicketID: m.TicketID, Amount: m.Amount, IssuedAt: m.IssuedAt, CalledAt: m.CalledAt}
}
