package service

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"antrian-api/internal/dto"
	"antrian-api/internal/model"

	"gorm.io/gorm"
)

type TicketService struct {
	DB *gorm.DB
}

func NewTicketService(db *gorm.DB) *TicketService {
	return &TicketService{DB: db}
}

func parseDate(s string) (time.Time, error) {
	return time.Parse(time.DateOnly, s)
}

func validStatus(s string) bool {
	return s == "draft" || s == "active" || s == "closed"
}

func (s *TicketService) Create(ctx context.Context, req dto.CreateTicketRequest) (model.Ticket, error) {
	name := strings.TrimSpace(req.Name)
	start, err1 := parseDate(req.StartDate)
	end, err2 := parseDate(req.EndDate)
	if name == "" || err1 != nil || err2 != nil || end.Before(start) || req.Qty <= 0 || req.Qty > 1_000_000 || req.Price < 0 || !validStatus(req.Status) {
		return model.Ticket{}, NewAppError(ErrInvalidInput, "data tiket tidak valid")
	}
	t := model.Ticket{
		Name:      name,
		Qty:       req.Qty,
		Remaining: req.Qty,
		Price:     req.Price,
		StartDate: start,
		EndDate:   end,
		Status:    req.Status,
	}
	if err := s.DB.WithContext(ctx).Create(&t).Error; err != nil {
		slog.ErrorContext(ctx, "ticket create failed", "name", name, "error", err)
		return model.Ticket{}, err
	}
	slog.InfoContext(ctx, "ticket created", "ticket_id", t.ID, "name", name, "qty", t.Qty, "price", t.Price, "status", t.Status)
	return t, nil
}

func (s *TicketService) GetByID(ctx context.Context, id int64, includeDeleted bool) (model.Ticket, error) {
	var t model.Ticket
	db := s.DB.WithContext(ctx).Where("id = ?", id)
	if !includeDeleted {
		db = db.Where("deleted_at IS NULL")
	}
	if err := db.First(&t).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return model.Ticket{}, NewAppError(ErrNotFound, "tiket tidak ditemukan")
		}
		return model.Ticket{}, err
	}
	return t, nil
}

func (s *TicketService) UpdateStatus(ctx context.Context, id int64, status string) error {
	if !validStatus(status) {
		return NewAppError(ErrInvalidInput, "status harus draft, active, atau closed")
	}
	res := s.DB.WithContext(ctx).Model(&model.Ticket{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{"status": status, "updated_at": time.Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NewAppError(ErrNotFound, "tiket tidak ditemukan")
	}
	slog.InfoContext(ctx, "ticket status updated", "ticket_id", id, "status", status)
	return nil
}

func (s *TicketService) Update(ctx context.Context, id int64, req dto.UpdateTicketRequest) (model.Ticket, error) {
	name := strings.TrimSpace(req.Name)
	start, err1 := parseDate(req.StartDate)
	end, err2 := parseDate(req.EndDate)
	if name == "" || err1 != nil || err2 != nil || end.Before(start) || req.Qty <= 0 || req.Qty > 1_000_000 || req.Price < 0 || !validStatus(req.Status) {
		return model.Ticket{}, NewAppError(ErrInvalidInput, "data tiket tidak valid")
	}
	var out model.Ticket
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Ticket
		if err := tx.Clauses().Where("id = ? AND deleted_at IS NULL", id).First(&t).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return NewAppError(ErrNotFound, "tiket tidak ditemukan")
			}
			return err
		}
		// compute reserved by active invoices & cart reservations
		var reserved int64
		if err := tx.Raw(`SELECT
			(SELECT COUNT(*) FROM invoices WHERE ticket_id = ? AND status IN ('waiting','waiting_list','called')) +
			(SELECT COALESCE(SUM(qty),0) FROM cart_items WHERE ticket_id = ? AND status = 'reserved')`, id, id).Scan(&reserved).Error; err != nil {
			return err
		}
		if int64(req.Qty) < reserved {
			return NewAppError(ErrConflict, "qty tidak boleh lebih kecil dari jumlah booking aktif")
		}
		newRemaining := req.Qty - int(reserved)
		updates := map[string]any{
			"name": name, "qty": req.Qty, "remaining": newRemaining, "price": req.Price,
			"start_date": start, "end_date": end, "status": req.Status, "updated_at": time.Now(),
		}
		if err := tx.Model(&model.Ticket{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).First(&out).Error
	})
	if err != nil {
		slog.ErrorContext(ctx, "ticket update failed", "ticket_id", id, "error", err)
		return model.Ticket{}, err
	}
	slog.InfoContext(ctx, "ticket updated", "ticket_id", id, "name", out.Name, "qty", out.Qty, "remaining", out.Remaining, "price", out.Price, "status", out.Status)
	return out, nil
}

func (s *TicketService) Delete(ctx context.Context, id int64) error {
	res := s.DB.WithContext(ctx).Model(&model.Ticket{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{"deleted_at": time.Now(), "updated_at": time.Now(), "status": "closed"})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NewAppError(ErrNotFound, "tiket tidak ditemukan")
	}
	slog.InfoContext(ctx, "ticket soft deleted", "ticket_id", id)
	return nil
}

type TicketListFilter struct {
	Status    string
	StartDate *time.Time
	EndDate   *time.Time
	MinQty    int
	ReadyOnly bool
}

func (s *TicketService) List(ctx context.Context, q dto.TicketFilter, readyOnly bool) ([]model.Ticket, error) {
	filter := TicketListFilter{ReadyOnly: readyOnly}
	if q.Status != "" {
		if !validStatus(q.Status) {
			return nil, NewAppError(ErrInvalidInput, "status tidak valid")
		}
		filter.Status = q.Status
	}
	if q.StartDate != "" {
		d, err := parseDate(q.StartDate)
		if err != nil {
			return nil, NewAppError(ErrInvalidInput, "start_date harus YYYY-MM-DD")
		}
		filter.StartDate = &d
	}
	if q.EndDate != "" {
		d, err := parseDate(q.EndDate)
		if err != nil {
			return nil, NewAppError(ErrInvalidInput, "end_date harus YYYY-MM-DD")
		}
		filter.EndDate = &d
	}
	if q.Qty != "" {
		n, err := strconv.Atoi(q.Qty)
		if err != nil || n < 0 {
			return nil, NewAppError(ErrInvalidInput, "qty tidak valid")
		}
		filter.MinQty = n
	}

	db := s.DB.WithContext(ctx).Model(&model.Ticket{}).Where("deleted_at IS NULL")
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	if filter.StartDate != nil {
		db = db.Where("end_date >= ?", *filter.StartDate)
	}
	if filter.EndDate != nil {
		db = db.Where("start_date <= ?", *filter.EndDate)
	}
	db = db.Where("remaining >= ?", filter.MinQty)
	if filter.ReadyOnly {
		db = db.Where("status = ? AND remaining > 0 AND (now() AT TIME ZONE 'Asia/Jakarta')::date BETWEEN start_date AND end_date", "active")
	}
	var tickets []model.Ticket
	if err := db.Order("start_date asc, id asc").Find(&tickets).Error; err != nil {
		return nil, err
	}
	return tickets, nil
}

func TicketToResource(t model.Ticket) dto.TicketResource {
	return dto.TicketResource{
		ID:        t.ID,
		Name:      t.Name,
		Qty:       t.Qty,
		Remaining: t.Remaining,
		Price:     t.Price,
		StartDate: t.StartDate.Format(time.DateOnly),
		EndDate:   t.EndDate.Format(time.DateOnly),
		Status:    t.Status,
	}
}
