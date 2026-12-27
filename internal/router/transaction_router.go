package router

import "github.com/gin-gonic/gin"

func RegisterTransactionRoutes(rg *gin.RouterGroup, deps Dependencies) {
	rg.GET("/transactions", perm(deps.PermissionChecker, "booking:own"), deps.TransactionHandler.MyTransactions)
}

func RegisterMyInvoiceRoutes(rg *gin.RouterGroup, deps Dependencies) {
	invoices := rg.Group("/", perm(deps.PermissionChecker, "order:own"))
	invoices.GET("/my/invoices", deps.TransactionHandler.MyInvoices)
	invoices.GET("/my/invoices/:id", deps.TransactionHandler.MyInvoiceDetail)
	invoices.GET("/invoices", deps.TransactionHandler.MyInvoices)
	invoices.GET("/invoices/:id", deps.TransactionHandler.MyInvoiceDetail)
}

func RegisterAdminRoutes(rg *gin.RouterGroup, deps Dependencies) {
	admin := rg.Group("/admin")
	RegisterAdminTicketRoutes(admin, deps)
	RegisterAdminUserRoutes(admin, deps)
	RegisterAdminRBACRoutes(admin, deps)
	RegisterAdminInvoiceRoutes(admin, deps)
}

func RegisterAdminUserRoutes(admin *gin.RouterGroup, deps Dependencies) {
	admin.GET("/users", perm(deps.PermissionChecker, "user:manage"), deps.UserHandler.List)
	admin.POST("/users", perm(deps.PermissionChecker, "user:manage"), deps.UserHandler.Create)
	admin.GET("/users/:id", perm(deps.PermissionChecker, "user:manage"), deps.UserHandler.GetByID)
	admin.PATCH("/users/:id", perm(deps.PermissionChecker, "user:manage"), deps.UserHandler.Update)
	admin.DELETE("/users/:id", perm(deps.PermissionChecker, "user:manage"), deps.UserHandler.Delete)
	admin.PATCH("/users/:id/role", perm(deps.PermissionChecker, "user:manage"), deps.UserHandler.SetRole)
}

func RegisterAdminRBACRoutes(admin *gin.RouterGroup, deps Dependencies) {
	rbac := admin.Group("/", perm(deps.PermissionChecker, "role:manage"))
	rbac.GET("/roles", deps.RBACHandler.ListRoles)
	rbac.POST("/roles", deps.RBACHandler.CreateRole)
	rbac.DELETE("/roles/:name", deps.RBACHandler.DeleteRole)
	rbac.GET("/roles/:name/permissions", deps.RBACHandler.RolePermissions)
	rbac.POST("/role-permissions", deps.RBACHandler.Grant)
	rbac.DELETE("/role-permissions", deps.RBACHandler.Revoke)

	perms := admin.Group("/", perm(deps.PermissionChecker, "permission:manage"))
	perms.GET("/permissions", deps.RBACHandler.ListPermissions)
	perms.POST("/permissions", deps.RBACHandler.CreatePermission)
	perms.DELETE("/permissions/:code", deps.RBACHandler.DeletePermission)
}

func RegisterAdminInvoiceRoutes(admin *gin.RouterGroup, deps Dependencies) {
	admin.GET("/invoices", perm(deps.PermissionChecker, "invoice:manage"), deps.InvoiceAdminHandler.List)
	admin.GET("/invoices/:id", perm(deps.PermissionChecker, "invoice:manage"), deps.InvoiceAdminHandler.GetByID)
	admin.PATCH("/invoices/:id/status", perm(deps.PermissionChecker, "invoice:manage"), deps.InvoiceAdminHandler.UpdateStatus)
	admin.GET("/transactions", perm(deps.PermissionChecker, "transaction:read"), deps.TransactionHandler.AdminList)
}
