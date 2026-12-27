package router

import "github.com/gin-gonic/gin"

func RegisterTicketRoutes(rg *gin.RouterGroup, deps Dependencies) {
	rg.GET("/tickets", perm(deps.PermissionChecker, "ticket:browse"), deps.TicketHandler.ListReady)
	rg.GET("/tickets/:id", perm(deps.PermissionChecker, "ticket:browse"), deps.TicketHandler.GetByID)
}

func RegisterAdminTicketRoutes(admin *gin.RouterGroup, deps Dependencies) {
	admin.POST("/tickets", perm(deps.PermissionChecker, "ticket:manage"), deps.TicketHandler.Create)
	admin.GET("/tickets", perm(deps.PermissionChecker, "ticket:manage"), deps.TicketHandler.ListAll)
	admin.GET("/tickets/:id", perm(deps.PermissionChecker, "ticket:manage"), deps.TicketHandler.GetByID)
	admin.PUT("/tickets/:id", perm(deps.PermissionChecker, "ticket:manage"), deps.TicketHandler.Update)
	admin.DELETE("/tickets/:id", perm(deps.PermissionChecker, "ticket:manage"), deps.TicketHandler.Delete)
	admin.PATCH("/tickets/:id/status", perm(deps.PermissionChecker, "ticket:manage"), deps.TicketHandler.UpdateStatus)
}
