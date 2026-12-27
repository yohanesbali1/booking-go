package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"antrian-api/internal/dto"
	"antrian-api/internal/model"
	"antrian-api/internal/service"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AddItem memesan stok tiket di DB selama 10 menit lalu menyinkronkan cart ke Dragonfly.
func (q *WaitingRoom) AddItem(ctx context.Context, sessionID string, userID int64, accessToken string, ticketID int64, qty int) (dto.CartResource, error) {
	val, err := q.Validate(ctx, accessToken, userID)
	if err != nil {
		return dto.CartResource{}, err
	}
	if val.SessionID != sessionID {
		return dto.CartResource{}, service.NewAppError(service.ErrForbidden, "access_token tidak sesuai session")
	}
	if qty <= 0 || ticketID <= 0 {
		return dto.CartResource{}, service.NewAppError(service.ErrInvalidInput, "ticket_id/qty tidak valid")
	}

	now := time.Now()
	var expiresAt time.Time
	err = q.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cart model.Cart
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("session_id = ? AND status = ?", sessionID, "open").First(&cart).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			cart = model.Cart{SessionID: sessionID, UserID: userID, Status: "open", ExpiresAt: now.Add(q.CartTTL), CreatedAt: now, UpdatedAt: now}
			if err := tx.Create(&cart).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else if !cart.ExpiresAt.After(now) {
			return service.NewAppError(service.ErrConflict, "cart sudah kedaluwarsa")
		}
		expiresAt = cart.ExpiresAt

		var ticket model.Ticket
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND deleted_at IS NULL", ticketID).First(&ticket).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return service.NewAppError(service.ErrNotFound, "tiket tidak ditemukan")
			}
			return err
		}
		var ok int
		if err := tx.Raw(`
			SELECT 1 FROM tickets
			WHERE id = ? AND deleted_at IS NULL AND status = 'active' AND remaining >= ?
			AND (now() AT TIME ZONE 'Asia/Jakarta')::date BETWEEN start_date AND end_date
		`, ticketID, qty).Scan(&ok).Error; err != nil {
			return err
		}
		if ok != 1 {
			return service.NewAppError(service.ErrConflict, "tiket tidak tersedia atau stok tidak cukup")
		}
		res := tx.Exec(`UPDATE tickets SET remaining = remaining - ?, updated_at = now()
			WHERE id = ? AND deleted_at IS NULL AND status = 'active' AND remaining >= ?`, qty, ticketID, qty)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return service.NewAppError(service.ErrConflict, "tiket tidak tersedia atau stok tidak cukup")
		}

		item := model.CartItem{
			CartID: cart.ID, UserID: userID, TicketID: ticketID, Qty: qty,
			UnitPrice: ticket.Price, Status: "reserved", ExpiresAt: expiresAt,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "cart_id"}, {Name: "ticket_id"}},
			DoUpdates: clause.Assignments(map[string]any{"qty": gorm.Expr("cart_items.qty + ?", qty), "status": "reserved", "updated_at": now}),
		}).Create(&item).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return dto.CartResource{}, err
	}

	res, err := cartCommitScript.Run(ctx, q.RDB,
		[]string{DataKey(accessToken), KeyActive, SessionKey(sessionID), CartKey(sessionID), CartItemsKey(sessionID), KeyCartExpiry},
		sessionID, strconv.FormatInt(userID, 10), accessToken, strconv.FormatInt(ticketID, 10), qty, nowMs(), expiresAt.UnixMilli(),
	).Slice()
	if err != nil || len(res) < 3 || scriptInt(res[0]) != 1 {
		// Kompensasi: lua gagal pasca-commit DB → kembalikan stok & batalkan item.
		slog.ErrorContext(ctx, "cart lua failed; compensating db", "session_id", sessionID, "ticket_id", ticketID, "error", err)
		q.compensateItem(ctx, sessionID, ticketID, qty)
		return dto.CartResource{}, q.redisErr(ctx, "cart_commit.lua", err)
	}
	return q.GetCart(ctx, sessionID, userID)
}

func (q *WaitingRoom) compensateItem(ctx context.Context, sessionID string, ticketID int64, qty int) {
	_ = q.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cart model.Cart
		if err := tx.Where("session_id = ? AND status = ?", sessionID, "open").First(&cart).Error; err != nil {
			return err
		}
		res := tx.Model(&model.CartItem{}).Where("cart_id = ? AND ticket_id = ? AND status = ?", cart.ID, ticketID, "reserved").
			Updates(map[string]any{"qty": gorm.Expr("GREATEST(qty - ?, 0)", qty), "status": "cancelled", "updated_at": time.Now()})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		return tx.Exec(`UPDATE tickets SET remaining = LEAST(remaining + ?, qty), updated_at = now() WHERE id = ? AND remaining < qty`, qty, ticketID).Error
	})
}

func (q *WaitingRoom) GetCart(ctx context.Context, sessionID string, userID int64) (dto.CartResource, error) {
	now := time.Now()
	var cart model.Cart
	err := q.DB.WithContext(ctx).Where("session_id = ? AND status = ?", sessionID, "open").First(&cart).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.CartResource{SessionID: sessionID, Items: []dto.CartItemResource{}}, nil
	}
	if err != nil {
		return dto.CartResource{}, err
	}
	if !cart.ExpiresAt.After(now) {
		return dto.CartResource{}, service.NewAppError(service.ErrConflict, "cart sudah kedaluwarsa")
	}
	var items []model.CartItem
	if err := q.DB.WithContext(ctx).Where("cart_id = ? AND status = ?", cart.ID, "reserved").Order("id asc").Find(&items).Error; err != nil {
		return dto.CartResource{}, err
	}
	out := dto.CartResource{
		SessionID: sessionID, Items: make([]dto.CartItemResource, 0, len(items)),
		ExpiresAt: cart.ExpiresAt, ExpiresIn: int64(time.Until(cart.ExpiresAt).Seconds()),
	}
	for _, it := range items {
		var t model.Ticket
		_ = q.DB.WithContext(ctx).Select("name").Where("id = ?", it.TicketID).First(&t).Error
		out.Items = append(out.Items, dto.CartItemResource{
			TicketID: it.TicketID, TicketName: t.Name, Qty: it.Qty,
			UnitPrice: it.UnitPrice, Subtotal: it.UnitPrice * int64(it.Qty),
		})
		out.TotalQty += it.Qty
		out.TotalAmount += it.UnitPrice * int64(it.Qty)
	}
	return out, nil
}

// RemoveItems melepaskan satu item atau seluruh cart (ticketID == 0) dan mengembalikan stok.
func (q *WaitingRoom) RemoveItems(ctx context.Context, sessionID string, userID int64, ticketID int64) error {
	var cleared bool
	err := q.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cart model.Cart
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("session_id = ? AND status = ?", sessionID, "open").First(&cart).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return service.NewAppError(service.ErrNotFound, "cart tidak ditemukan")
			}
			return err
		}
		qb := tx.Model(&model.CartItem{}).Where("cart_id = ? AND status = ?", cart.ID, "reserved")
		if ticketID > 0 {
			qb = qb.Where("ticket_id = ?", ticketID)
		}
		var items []model.CartItem
		if err := qb.Find(&items).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			return service.NewAppError(service.ErrNotFound, "item tidak ditemukan di cart")
		}
		for _, it := range items {
			if err := tx.Exec(`UPDATE tickets SET remaining = LEAST(remaining + ?, qty), updated_at = now() WHERE id = ? AND remaining < qty`, it.Qty, it.TicketID).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.CartItem{}).Where("id = ? AND status = ?", it.ID, "reserved").Update("status", "cancelled").Error; err != nil {
				return err
			}
		}
		var left int64
		if err := tx.Model(&model.CartItem{}).Where("cart_id = ? AND status = ?", cart.ID, "reserved").Count(&left).Error; err != nil {
			return err
		}
		cleared = left == 0
		if cleared {
			return tx.Model(&model.Cart{}).Where("id = ?", cart.ID).Update("status", "cancelled").Error
		}
		return nil
	})
	if err != nil {
		return err
	}
	if ticketID > 0 {
		_ = q.RDB.HDel(ctx, CartItemsKey(sessionID), strconv.FormatInt(ticketID, 10)).Err()
	} else {
		cleared = true
	}
	if cleared {
		_ = q.RDB.Del(ctx, CartKey(sessionID), CartItemsKey(sessionID)).Err()
		_ = q.RDB.ZRem(ctx, KeyCartExpiry, sessionID).Err()
	}
	return nil
}

// Order mengkonversi cart menjadi invoice + invoice_items; slot active tetap berlaku selama heartbeat.
func (q *WaitingRoom) Order(ctx context.Context, sessionID string, userID int64, accessToken, note string) (dto.OrderResource, error) {
	val, err := q.Validate(ctx, accessToken, userID)
	if err != nil {
		return dto.OrderResource{}, err
	}
	if val.SessionID != sessionID {
		return dto.OrderResource{}, service.NewAppError(service.ErrForbidden, "access_token tidak sesuai session")
	}

	var out dto.OrderResource
	err = q.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		var cart model.Cart
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("session_id = ? AND status = ?", sessionID, "open").First(&cart).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return service.NewAppError(service.ErrNotFound, "cart kosong")
			}
			return err
		}
		if !cart.ExpiresAt.After(now) {
			return service.NewAppError(service.ErrConflict, "cart sudah kedaluwarsa")
		}
		var items []model.CartItem
		if err := tx.Where("cart_id = ? AND status = ?", cart.ID, "reserved").Order("id asc").Find(&items).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			return service.NewAppError(service.ErrNotFound, "cart kosong")
		}

		var amount int64
		invoice := model.Invoice{
			InvoiceNo: fmt.Sprintf("INV-%s-TMP-%s", now.Format("20060102"), sessionID),
			UserID:    userID, Amount: 0, Status: "issued", Source: "cart_order",
			IssuedAt: now, UpdatedAt: now,
		}
		if err := tx.Create(&invoice).Error; err != nil {
			return err
		}
		invoiceNo := fmt.Sprintf("INV-%s-%06d", now.Format("20060102"), invoice.ID)
		for _, it := range items {
			var t model.Ticket
			if err := tx.Select("name").Where("id = ?", it.TicketID).First(&t).Error; err != nil {
				return err
			}
			subtotal := it.UnitPrice * int64(it.Qty)
			amount += subtotal
			if err := tx.Create(&model.InvoiceItem{
				InvoiceID: invoice.ID, TicketID: it.TicketID, TicketName: t.Name,
				Qty: it.Qty, UnitPrice: it.UnitPrice, Subtotal: subtotal,
			}).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&model.Invoice{}).Where("id = ?", invoice.ID).
			Updates(map[string]any{"invoice_no": invoiceNo, "amount": amount}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.CartItem{}).Where("cart_id = ? AND status = ?", cart.ID, "reserved").Update("status", "converted").Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Cart{}).Where("id = ?", cart.ID).Update("status", "converted").Error; err != nil {
			return err
		}
		res := tx.Raw(`SELECT id, invoice_no, user_id, ticket_id, amount, status, source, issued_at, updated_at
			FROM invoices WHERE id = ?`, invoice.ID).Scan(&invoice)
		if res.Error != nil {
			return res.Error
		}
		out = dto.OrderResource{
			InvoiceID: invoice.ID, InvoiceNo: invoice.InvoiceNo,
			Amount: invoice.Amount, Status: invoice.Status, Items: make([]dto.InvoiceItemResource, 0, len(items)),
		}
		for _, it := range items {
			var t model.Ticket
			_ = tx.Select("name").Where("id = ?", it.TicketID).First(&t).Error
			out.Items = append(out.Items, dto.InvoiceItemResource{
				TicketID: it.TicketID, TicketName: t.Name, Qty: it.Qty,
				UnitPrice: it.UnitPrice, Subtotal: it.UnitPrice * int64(it.Qty),
			})
		}
		return nil
	})
	if err != nil {
		var appErr *service.AppError
		if !errors.As(err, &appErr) {
			slog.ErrorContext(ctx, "order transaction failed", "session_id", sessionID, "user_id", userID, "error", err)
		}
		return dto.OrderResource{}, err
	}
	released, releaseErr := q.ReleaseSession(ctx, sessionID, userID, accessToken, "leave")
	if releaseErr != nil {
		slog.ErrorContext(ctx, "order queue session cleanup failed", "session_id", sessionID, "invoice_id", out.InvoiceID, "error", releaseErr)
		return dto.OrderResource{}, service.NewAppError(service.ErrUnavailable, "order berhasil dibuat, tetapi cart tidak berhasil dilepas")
	}
	if err := q.RDB.Del(ctx, DataKey(accessToken), CartKey(sessionID), CartItemsKey(sessionID)).Err(); err != nil {
		slog.ErrorContext(ctx, "order Redis cleanup failed", "session_id", sessionID, "invoice_id", out.InvoiceID, "error", err)
		return dto.OrderResource{}, service.NewAppError(service.ErrUnavailable, "order berhasil dibuat, tetapi cart Redis tidak berhasil dihapus")
	}
	if err := q.RDB.ZRem(ctx, KeyCartExpiry, sessionID).Err(); err != nil {
		slog.ErrorContext(ctx, "order cart index cleanup failed", "session_id", sessionID, "invoice_id", out.InvoiceID, "error", err)
		return dto.OrderResource{}, service.NewAppError(service.ErrUnavailable, "order berhasil dibuat, tetapi indeks cart tidak berhasil dihapus")
	}
	promoted, promoteErr := q.Promote(ctx)
	if promoteErr != nil {
		slog.ErrorContext(ctx, "order queue promotion failed", "session_id", sessionID, "invoice_id", out.InvoiceID, "error", promoteErr)
		return dto.OrderResource{}, service.NewAppError(service.ErrUnavailable, "order berhasil dibuat, tetapi antrean tidak berhasil dipromosikan")
	}
	slog.InfoContext(ctx, "order created from cart", "invoice_id", out.InvoiceID, "session_id", sessionID, "user_id", userID, "amount", out.Amount)
	if released || promoted > 0 {
		slog.InfoContext(ctx, "order released waiting room capacity", "session_id", sessionID, "released", released, "promoted", promoted)
	}
	return out, nil
}

// releaseCartDB mengembalikan seluruh stok reserved milik satu session (idempoten).
func (q *WaitingRoom) releaseCartDB(ctx context.Context, sessionID, _ string, _ string) error {
	if q.DB == nil {
		return nil
	}
	return q.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cart model.Cart
		if err := tx.Where("session_id = ? AND status = ?", sessionID, "open").First(&cart).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		var items []model.CartItem
		if err := tx.Where("cart_id = ? AND status = ?", cart.ID, "reserved").Find(&items).Error; err != nil {
			return err
		}
		for _, it := range items {
			if err := tx.Exec(`UPDATE tickets SET remaining = LEAST(remaining + ?, qty), updated_at = now() WHERE id = ? AND remaining < qty`, it.Qty, it.TicketID).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.CartItem{}).Where("id = ? AND status = ?", it.ID, "reserved").Update("status", "expired").Error; err != nil {
				return err
			}
		}
		return tx.Model(&model.Cart{}).Where("id = ? AND status = ?", cart.ID, "open").Update("status", "expired").Error
	})
}

// ExpireCarts memproses cart Dragonfly yang melewati TTL 10 menit, reset state user, lalu promosi antrean.
func (q *WaitingRoom) ExpireCarts(ctx context.Context) (int, error) {
	now := nowMs()
	sids, err := q.RDB.ZRangeByScore(ctx, KeyCartExpiry, &redis.ZRangeBy{Min: "-inf", Max: strconv.FormatInt(now, 10), Count: 50}).Result()
	if err != nil {
		return 0, q.redisErr(ctx, "cart_expiry.zrange", err)
	}
	expired := 0
	for _, sid := range sids {
		ok, err := q.ReleaseSession(ctx, sid, 0, "", "cart")
		if err != nil {
			return expired, err
		}
		if ok {
			expired++
			slog.InfoContext(ctx, "cart expired; user state reset", "session_id", sid)
		}
	}
	if expired > 0 {
		if _, err := q.Promote(ctx); err != nil {
			return expired, err
		}
	}
	if err := q.expireStaleDBCarts(ctx, time.Now()); err != nil {
		return expired, err
	}
	return expired, nil
}

// expireStaleDBCarts menjaring cart reserved yang sudah lewat TTL di DB (mis. setelah Dragonfly restart).
func (q *WaitingRoom) expireStaleDBCarts(ctx context.Context, now time.Time) error {
	var cartIDs []int64
	if err := q.DB.WithContext(ctx).Model(&model.Cart{}).
		Where("status = ? AND expires_at <= ?", "open", now).Pluck("id", &cartIDs).Error; err != nil {
		return err
	}
	for _, id := range cartIDs {
		err := q.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var items []model.CartItem
			if err := tx.Where("cart_id = ? AND status = ?", id, "reserved").Find(&items).Error; err != nil {
				return err
			}
			for _, it := range items {
				if err := tx.Exec(`UPDATE tickets SET remaining = LEAST(remaining + ?, qty), updated_at = now() WHERE id = ? AND remaining < qty`, it.Qty, it.TicketID).Error; err != nil {
					return err
				}
				if err := tx.Model(&model.CartItem{}).Where("id = ? AND status = ?", it.ID, "reserved").Update("status", "expired").Error; err != nil {
					return err
				}
			}
			return tx.Model(&model.Cart{}).Where("id = ? AND status = ?", id, "open").Update("status", "expired").Error
		})
		if err != nil {
			return err
		}
	}
	return nil
}
