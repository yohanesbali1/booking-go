package router

import (
	"log/slog"
	"net/http"

	"antrian-api/internal/handler"
	"antrian-api/internal/middleware"

	"github.com/gin-gonic/gin"
)

type Dependencies struct {
	AuthHandler         *handler.AuthHandler
	TicketHandler       *handler.TicketHandler
	QueueHandler        *handler.QueueHandler
	CartHandler         *handler.CartHandler
	UserHandler         *handler.UserHandler
	TransactionHandler  *handler.TransactionHandler
	RBACHandler         *handler.RBACHandler
	InvoiceAdminHandler *handler.InvoiceAdminHandler
	JWTSecret           []byte
	PermissionChecker   middleware.PermissionChecker
	QueueGuard          gin.HandlerFunc
	Logger              *slog.Logger
	OTELEnabled         bool
}

func New(deps Dependencies) *gin.Engine {
	r := gin.New()
	r.Use(
		middleware.RequestLogger(deps.Logger, "antrian-api", deps.OTELEnabled),
		middleware.RecoveryWithLogger(deps.Logger),
	)

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "Application is running",
			"status":  "success",
			"app":     "Antrian Tiket API",
		})
	})
	r.GET("/health", func(c *gin.Context) {
		if err := deps.QueueHandler.Room.RDB.Ping(c.Request.Context()).Err(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "dragonfly tidak tersedia"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "message": "ok", "data": gin.H{"status": "healthy", "dragonfly": "up"}})
	})

	api := r.Group("/api")
	RegisterAuthRoutes(api, deps)

	queueAuth := api.Group("/", middleware.Auth(deps.JWTSecret))
	RegisterQueueRoutes(queueAuth, deps)

	auth := api.Group("/", middleware.Auth(deps.JWTSecret))
	RegisterUserRoutes(auth, deps)
	RegisterAdminRoutes(auth, deps)
	RegisterMyInvoiceRoutes(auth, deps)

	customer := auth.Group("/", deps.QueueGuard)
	RegisterTicketRoutes(customer, deps)
	RegisterCartRoutes(customer, deps)
	RegisterTransactionRoutes(customer, deps)

	return r
}

func perm(checker middleware.PermissionChecker, name string) gin.HandlerFunc {
	return middleware.RequirePermission(checker, name)
}
