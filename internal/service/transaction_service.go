package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"antrian-api/internal/dto"
	"antrian-api/internal/model"

	"gorm.io/gorm"
)

type TransactionService struct {
	DB *gorm.DB
}

func NewTransactionService(db *gorm.DB) *TransactionService { return &TransactionService{DB: db} }

func (s *TransactionService) ListByUser(ctx context.Context, userID int64, limit, offset int) ([]model.Transaction, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var rows []model.Transaction
	err := s.DB.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("id desc").Limit(limit).Offset(offset).
		Find(&rows).Error
	return rows, err
}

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

type AdminTxFilter struct {
	UserID   int64
	TicketID int64
	Status   string
	Type     string
	DateFrom *time.Time
	DateTo   *time.Time
	Limit    int
	Offset   int
}

func (s *TransactionService) ListAdmin(ctx context.Context, q dto.AdminTransactionFilter) ([]model.Transaction, dto.TransactionSummaryResource, error) {
	f := AdminTxFilter{Limit: 20}
	if q.UserID != "" {
		id, err := strconv.ParseInt(q.UserID, 10, 64)
		if err != nil || id <= 0 {
			return nil, dto.TransactionSummaryResource{}, NewAppError(ErrInvalidInput, "user_id tidak valid")
		}
		f.UserID = id
	}
	if q.TicketID != "" {
		id, err := strconv.ParseInt(q.TicketID, 10, 64)
		if err != nil || id <= 0 {
			return nil, dto.TransactionSummaryResource{}, NewAppError(ErrInvalidInput, "ticket_id tidak valid")
		}
		f.TicketID = id
	}
	if q.Status != "" {
		f.Status = strings.TrimSpace(q.Status)
	}
	if q.Type != "" {
		f.Type = strings.TrimSpace(q.Type)
	}
	if q.DateFrom != "" {
		t, err := time.Parse(time.DateOnly, q.DateFrom)
		if err != nil {
			return nil, dto.TransactionSummaryResource{}, NewAppError(ErrInvalidInput, "date_from harus YYYY-MM-DD")
		}
		f.DateFrom = &t
	}
	if q.DateTo != "" {
		t, err := time.Parse(time.DateOnly, q.DateTo)
		if err != nil {
			return nil, dto.TransactionSummaryResource{}, NewAppError(ErrInvalidInput, "date_to harus YYYY-MM-DD")
		}
		// inclusive end date
		end := t.Add(24*time.Hour - time.Nanosecond)
		f.DateTo = &end
	}
	if q.Limit != "" {
		n, err := strconv.Atoi(q.Limit)
		if err != nil || n <= 0 || n > 100 {
			return nil, dto.TransactionSummaryResource{}, NewAppError(ErrInvalidInput, "limit tidak valid")
		}
		f.Limit = n
	}
	page := 1
	if q.Page != "" {
		n, err := strconv.Atoi(q.Page)
		if err != nil || n <= 0 {
			return nil, dto.TransactionSummaryResource{}, NewAppError(ErrInvalidInput, "page tidak valid")
		}
		page = n
	}
	f.Offset = (page - 1) * f.Limit

	db := s.DB.WithContext(ctx).Model(&model.Transaction{})
	if f.UserID > 0 {
		db = db.Where("user_id = ?", f.UserID)
	}
	if f.TicketID > 0 {
		db = db.Where("ticket_id = ?", f.TicketID)
	}
	if f.Status != "" {
		db = db.Where("status = ?", f.Status)
	}
	if f.Type != "" {
		db = db.Where("type = ?", f.Type)
	}
	if f.DateFrom != nil {
		db = db.Where("created_at >= ?", *f.DateFrom)
	}
	if f.DateTo != nil {
		db = db.Where("created_at <= ?", *f.DateTo)
	}

	var summary dto.TransactionSummaryResource
	if err := db.Session(&gorm.Session{}).Count(&summary.TotalTransactions).Error; err != nil {
		return nil, dto.TransactionSummaryResource{}, err
	}
	// sum amount over filtered set
	var sum struct{ Total int64 }
	if err := db.Session(&gorm.Session{}).Select("COALESCE(SUM(amount),0) as total").Scan(&sum).Error; err != nil {
		return nil, dto.TransactionSummaryResource{}, err
	}
	summary.TotalAmount = sum.Total

	var rows []model.Transaction
	if err := db.Order("id desc").Limit(f.Limit).Offset(f.Offset).Find(&rows).Error; err != nil {
		return nil, dto.TransactionSummaryResource{}, err
	}
	return rows, summary, nil
}

func InvoiceToResource(m model.Invoice) dto.InvoiceResource {
	return dto.InvoiceResource{ID: m.ID, InvoiceNo: m.InvoiceNo, TicketID: m.TicketID, Amount: m.Amount, Status: m.Status, IssuedAt: m.IssuedAt, CalledAt: m.CalledAt}
}

func TransactionToResource(m model.Transaction) dto.TransactionResource {
	return dto.TransactionResource{ID: m.ID, InvoiceID: m.InvoiceID, UserID: m.UserID, TicketID: m.TicketID, Type: m.Type, Status: m.Status, Amount: m.Amount, Note: m.Note, CreatedAt: m.CreatedAt}
}
