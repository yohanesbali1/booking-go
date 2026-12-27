package service

import (
	"context"
	"time"

	"antrian-api/internal/model"

	"gorm.io/gorm"
)

type InvoiceAdminService struct {
	DB *gorm.DB
}

func NewInvoiceAdminService(db *gorm.DB) *InvoiceAdminService {
	return &InvoiceAdminService{DB: db}
}

func validInvoiceStatus(s string) bool {
	switch s {
	case "issued", "paid", "done", "cancelled", "refunded":
		return true
	}
	return false
}

func (s *InvoiceAdminService) List(ctx context.Context, status string, limit, offset int) ([]model.Invoice, error) {
	if status != "" && !validInvoiceStatus(status) {
		return nil, NewAppError(ErrInvalidInput, "status invoice tidak valid")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	db := s.DB.WithContext(ctx).Model(&model.Invoice{})
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var rows []model.Invoice
	err := db.Order("id desc").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func (s *InvoiceAdminService) GetByID(ctx context.Context, id int64) (model.Invoice, []model.InvoiceItem, error) {
	var inv model.Invoice
	if err := s.DB.WithContext(ctx).First(&inv, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return model.Invoice{}, nil, NewAppError(ErrNotFound, "invoice tidak ditemukan")
		}
		return model.Invoice{}, nil, err
	}
	var items []model.InvoiceItem
	if err := s.DB.WithContext(ctx).Where("invoice_id = ?", id).Order("id asc").Find(&items).Error; err != nil {
		return model.Invoice{}, nil, err
	}
	return inv, items, nil
}

func (s *InvoiceAdminService) UpdateStatus(ctx context.Context, id int64, status string) (model.Invoice, error) {
	if !validInvoiceStatus(status) {
		return model.Invoice{}, NewAppError(ErrInvalidInput, "status harus issued, paid, done, cancelled, atau refunded")
	}
	var inv model.Invoice
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Invoice{}).Where("id = ?", id).Updates(map[string]any{"status": status, "updated_at": time.Now()})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return NewAppError(ErrNotFound, "invoice tidak ditemukan")
		}
		if err := tx.First(&inv, id).Error; err != nil {
			return err
		}
		return tx.Create(&model.Transaction{
			InvoiceID: &inv.ID, UserID: inv.UserID, TicketID: nil,
			Type: "INVOICE_STATUS_" + status, Status: status, Amount: inv.Amount,
			Note: "Status invoice diperbarui admin", CreatedAt: time.Now(),
		}).Error
	})
	return inv, err
}
